package httpserver

import (
	"strings"
	"testing"

	"github.com/dsrtusr88/uplink-go/internal/prowlarr"
)

func TestMatchProwlarrIndexerUsesAliases(t *testing.T) {
	section := trackersBuilderSection()
	if section == nil {
		t.Fatalf("trackers section not parsed")
	}
	tests := []struct {
		name    string
		indexer prowlarr.Indexer
		want    string
	}{
		{
			name: "Direct match",
			indexer: prowlarr.Indexer{
				Name:           "Aither",
				Implementation: "Aither",
			},
			want: "AITHER",
		},
		{
			name: "Alias from README",
			indexer: prowlarr.Indexer{
				Name:           "TV Chaos UK",
				Implementation: "TVChaosUK",
			},
			want: "TVC",
		},
		{
			name: "Typo handled via fuzzy alias",
			indexer: prowlarr.Indexer{
				Name:           "SkipTheCommercials",
				Implementation: "SkipTheCommercials",
			},
			want: "STC",
		},
		{
			name: "Accented characters normalized",
			indexer: prowlarr.Indexer{
				Name:           "BrasilJapao-Share",
				Implementation: "BrasilJapao-Share",
			},
			want: "BJS",
		},
		{
			name: "No matching tracker",
			indexer: prowlarr.Indexer{
				Name: "MadeUp Tracker",
			},
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, subsection := matchProwlarrIndexer(tt.indexer, section)
			if got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
			if tt.want == "" {
				if subsection != nil {
					t.Fatalf("expected no subsection, got %+v", subsection)
				}
				return
			}
			if subsection == nil {
				t.Fatalf("expected subsection for %q", tt.want)
			}
			if strings.ToUpper(strings.TrimSpace(subsection.Name)) != tt.want {
				t.Fatalf("subsection name %q does not match %q", subsection.Name, tt.want)
			}
		})
	}
}
