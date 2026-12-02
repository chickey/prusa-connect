package routes_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/routesapi"

	"github.com/prusa3d/materials/internal/importer"
	"github.com/prusa3d/materials/internal/routes"
)

// stage writes a catalogue ZIP where the host stages an upload's body, and
// answers its path relative to the data directory.
func (h harness) stage(t *testing.T) string {
	t.Helper()

	var buf bytes.Buffer

	w := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"r-main/data/brands/b.yaml":      "uuid: 863c5f0c-04a5-50c9-b5a2-5a8e81d5821f\nslug: b\nname: B\n",
		"r-main/data/materials/b/m.yaml": "uuid: 1b4e28ba-2fa1-11d2-883f-0016d3cca427\nslug: m\nname: M\nbrand:\n  slug: b\n",
		"r-main/data/manifest.yaml":      "data_hash: h1\n",
	} {
		f, _ := w.Create(name)
		_, _ = f.Write([]byte(body))
	}

	_ = w.Close()

	if err := os.MkdirAll(filepath.Join(h.data, "staged"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(h.data, "staged", "BODY"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	return "staged/BODY"
}

// upload sends POST /catalogue/upload as alice with the body the host staged
// at staged, and answers the status and the JSON body.
func (h harness) upload(t *testing.T, staged string) (int, map[string]any) {
	t.Helper()

	request, err := routesapi.Request{
		Method: http.MethodPost, Path: "/catalogue/upload", Principal: "user:alice", BodyFile: staged,
	}.HTTP(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	h.handler.ServeHTTP(recorder, request)

	var answer map[string]any
	_ = json.Unmarshal(recorder.Body.Bytes(), &answer)

	return recorder.Code, answer
}

// leftovers is the catalogue files the module left in its data directory.
func (h harness) leftovers(t *testing.T) []string {
	t.Helper()

	left, err := filepath.Glob(filepath.Join(h.data, "materials-catalogue-*.zip"))
	if err != nil {
		t.Fatal(err)
	}

	return left
}

func (h harness) settle(t *testing.T) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); h.imp.Status().Phase == importer.Running; {
		if time.Now().After(deadline) {
			t.Fatal("the import never finished")
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func TestAnUploadAnswers202AndImports(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	staged := h.stage(t)

	status, answer := h.upload(t, staged)
	if status != http.StatusAccepted || answer["import"].(map[string]any)["phase"] != "running" ||
		answer["uploads"] != true {
		t.Fatalf("the upload answered %d %v", status, answer)
	}

	// An upload has nothing to download: it starts at reading the ZIP, and
	// may be storing already when the answer is written.
	if step := answer["import"].(map[string]any)["step"]; step != "read" && step != "store" {
		t.Errorf("the upload's answer names the step %v", step)
	}

	h.settle(t)

	if _, answer = h.send(t, "user:alice", http.MethodGet, "/catalogue", ""); answer["loaded"] != true {
		t.Errorf("the catalogue after an upload reads %v", answer)
	}

	if _, err := os.Stat(filepath.Join(h.data, staged)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the staged body is still there: %v", err)
	}

	if left := h.leftovers(t); len(left) != 0 {
		t.Errorf("the upload left %v", left)
	}
}

func TestAnUploadWithoutAStagedBodyIsRefused(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)

	if status, answer := h.upload(
		t,
		"",
	); status != http.StatusBadRequest ||
		answer["code"] != routes.InvalidQuery.Name {
		t.Errorf("an upload with no staged body answered %d %v", status, answer)
	}
}

func TestAnUploadDuringAnImportIsRefusedAndLeavesNoFile(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	h := newHarness(t, func(context.Context, importer.Report) (io.ReaderAt, int64, error) {
		<-release

		return nil, 0, errors.New("the test let it go")
	})

	if status, _ := h.send(t, "user:alice", http.MethodPost, "/catalogue/download", ""); status != http.StatusAccepted {
		t.Fatalf("the download answered %d", status)
	}

	status, answer := h.upload(t, h.stage(t))
	if status != http.StatusConflict || answer["code"] != routes.ImportRunning.Name {
		t.Errorf("an upload during a download answered %d %v", status, answer)
	}

	if left := h.leftovers(t); len(left) != 0 {
		t.Errorf("a refused upload left %v", left)
	}

	close(release)
	h.settle(t)
}

func TestAManagedCatalogueRefusesDownloadAndUpload(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.handler = routes.New(h.store, h.imp, routes.Sources{DataDir: h.data, Managed: true}, h.live, h.fleet,
		h.seen, h.access)
	staged := h.stage(t)

	status, answer := h.send(t, "user:alice", http.MethodPost, "/catalogue/download", "")
	if status != http.StatusConflict || answer["code"] != routes.CatalogueManaged.Name {
		t.Errorf("a download of a managed catalogue answered %d %v", status, answer)
	}

	status, answer = h.upload(t, staged)
	if status != http.StatusConflict || answer["code"] != routes.CatalogueManaged.Name {
		t.Errorf("an upload of a managed catalogue answered %d %v", status, answer)
	}

	if _, err := os.Stat(filepath.Join(h.data, staged)); err != nil {
		t.Errorf("the module touched a body it refused: %v", err)
	}

	if _, answer = h.send(t, "user:alice", http.MethodGet, "/catalogue", ""); answer["managed"] != true {
		t.Errorf("a managed catalogue reads %v", answer)
	}
}

func TestTheCatalogueCarriesTheStepOfARunningImport(t *testing.T) {
	t.Parallel()

	reported, release := make(chan struct{}), make(chan struct{})
	h := newHarness(t, func(_ context.Context, report importer.Report) (io.ReaderAt, int64, error) {
		report(5, 0)
		close(reported)
		<-release

		return nil, 0, errors.New("the test let it go")
	})

	h.send(t, "user:alice", http.MethodPost, "/catalogue/download", "")
	<-reported

	_, answer := h.send(t, "user:alice", http.MethodGet, "/catalogue", "")
	run := answer["import"].(map[string]any)

	if _, hasTotal := run["total"]; run["step"] != "download" || run["done"] != float64(5) || hasTotal {
		t.Errorf("a running download reads %v", run)
	}

	close(release)
	h.settle(t)
}

// An instance without the staged route in its grant gets the body inline,
// so the module never gets a file.
func TestAnUploadWithoutTheGrantedRouteIsRefused(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.handler = routes.New(h.store, h.imp, routes.Sources{DataDir: h.data}, h.live, h.fleet, h.seen, h.access)

	status, answer := h.upload(t, "")
	if status != http.StatusConflict || answer["code"] != routes.UploadNotApproved.Name {
		t.Errorf("an upload without the granted route answered %d %v", status, answer)
	}

	if _, answer = h.send(t, "user:alice", http.MethodGet, "/catalogue", ""); answer["uploads"] != false {
		t.Errorf("the catalogue without the granted route reads %v", answer)
	}
}
