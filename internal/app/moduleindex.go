package app

import (
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/prusa3d/prusa-connect/internal/app/config/install"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
)

// moduleIndexFile is the document an index is written as: one row per module,
// under a key that says what the list is.
type moduleIndexFile struct {
	Modules []moduleIndexRow `json:"modules"`
}

// moduleIndexRow is one offer as the file spells it. The request keys are
// pointers because a row that states none is a row whose requests are unknown,
// and one that states an empty list asks for nothing.
type moduleIndexRow struct {
	// The file types the release claims.
	fileTypeClaims

	Module            string                   `json:"module"`
	Name              string                   `json:"name"`
	Description       string                   `json:"description"`
	Version           string                   `json:"version"`
	Source            string                   `json:"source"`
	Sha256            string                   `json:"sha256"`
	Kind              string                   `json:"kind"`
	Author            string                   `json:"author"`
	Permissions       *[]string                `json:"permissions,omitempty"`
	Checks            *[]string                `json:"checks,omitempty"`
	Events            *map[string]string       `json:"events,omitempty"`
	CheckAbsentPeople *bool                    `json:"check_absent_people,omitempty"`
	ListPeople        *bool                    `json:"list_people,omitempty"`
	Calls             *[]string                `json:"calls,omitempty"`
	PublicRoutes      *[]string                `json:"public_routes,omitempty"`
	StagedRoutes      *[]install.StagedRoute   `json:"staged_routes,omitempty"`
	RequestHeaders    *[]install.RequestHeader `json:"request_headers,omitempty"`
	RecordsMiB        *int                     `json:"records_mib,omitempty"`
	MemoryMiB         *int                     `json:"memory_mib,omitempty"`
	Listen            *[]install.ListenAsk     `json:"listen,omitempty"`
	Data              *bool                    `json:"data,omitempty"`
	Database          *bool                    `json:"database,omitempty"`
	AllowedOrigins    *[]string                `json:"allowed_origins,omitempty"`

	// The release's require, suggest and conflict, in Composer's shape.
	Require  map[string]string `json:"require,omitempty"`
	Suggest  map[string]string `json:"suggest,omitempty"`
	Conflict map[string]string `json:"conflict,omitempty"`
}

// readModuleIndex reads the index file, and answers an empty list for a
// deployment that has none.
//
// A file that is not there is not a failure. A server with nothing to offer is
// the ordinary case, and a marketplace page that had to handle an error to show
// an empty screen would show the error instead.
func readModuleIndex(path string) ([]httpapi.ModuleOffer, error) {
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []httpapi.ModuleOffer{}, nil
	}

	if err != nil {
		return nil, httpfault.Unexpected("read the module index")
	}

	if len(body) > maxIndexBytes {
		return nil, httpfault.Unexpected("read the module index, which is larger than this server reads")
	}

	var document moduleIndexFile

	if err = json.Unmarshal(body, &document); err != nil {
		return nil, httpfault.Unexpected("read the module index, which is not the document this server reads")
	}

	offers := make([]httpapi.ModuleOffer, 0, len(document.Modules))

	for _, row := range document.Modules {
		if strings.TrimSpace(row.Module) == "" {
			continue
		}

		offer := httpapi.ModuleOffer{
			Module:      row.Module,
			Name:        row.Name,
			Description: row.Description,
			Version:     row.Version,
			Source:      row.Source,
			Sha256:      row.Sha256,
			Kind:        row.Kind,
			Author:      row.Author,
		}

		requestsOf(&offer, row)
		dependenciesOf(&offer, row)

		offers = append(offers, offer)
	}

	return offers, nil
}
