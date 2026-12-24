package notionsync

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

var notionEnvAllVars = map[string]string{
	"NOTION_TOKEN":                 "tok-123",
	"NOTION_PAGE_IDS":              "page-1,page-2,page-3",
	"NOTION_MASTER_CARDGROUP_NAME": "My Cards",
	"NOTION_SYNC_TOKEN":            "sync-tok",
}

// Setting empty values with t.Setenv ensures cleanup restores the process environment.
func setNotionEnv(t *testing.T, overrides map[string]string) {
	t.Helper()
	for k, v := range notionEnvAllVars {
		if ov, ok := overrides[k]; ok {
			t.Setenv(k, ov)
		} else {
			t.Setenv(k, v)
		}
	}
}

func TestOptionalConfigFromEnv(t *testing.T) {
	t.Run("all vars set: cfg fully populated, missing nil, err nil", func(t *testing.T) {
		setNotionEnv(t, nil)
		cfg, missing, err := OptionalConfigFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(missing) != 0 {
			t.Fatalf("missing = %v, want nil", missing)
		}
		if cfg.NotionToken != "tok-123" {
			t.Errorf("NotionToken = %q, want %q", cfg.NotionToken, "tok-123")
		}
		if cfg.HandlerConfig.Token != "sync-tok" {
			t.Errorf("HandlerConfig.Token = %q, want %q", cfg.HandlerConfig.Token, "sync-tok")
		}
		if cfg.HandlerConfig.MasterCardgroupName != "My Cards" {
			t.Errorf("MasterCardgroupName = %q, want %q", cfg.HandlerConfig.MasterCardgroupName, "My Cards")
		}
		wantPageIDs := []string{"page-1", "page-2", "page-3"}
		if !reflect.DeepEqual(cfg.HandlerConfig.PageIDs, wantPageIDs) {
			t.Errorf("PageIDs = %v, want %v", cfg.HandlerConfig.PageIDs, wantPageIDs)
		}
	})

	t.Run("all vars set + NOTION_PAGE_IDS commas only: missing nil, err non-nil", func(t *testing.T) {
		setNotionEnv(t, map[string]string{"NOTION_PAGE_IDS": ",,,"})
		_, missing, err := OptionalConfigFromEnv()
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !strings.Contains(err.Error(), "must contain at least one page id") {
			t.Errorf("error %q does not contain expected message", err.Error())
		}
		if len(missing) != 0 {
			t.Errorf("missing = %v, want nil", missing)
		}
	})

	t.Run("trailing whitespace in NOTION_TOKEN is trimmed", func(t *testing.T) {
		setNotionEnv(t, map[string]string{"NOTION_TOKEN": "tok-123 "})
		cfg, missing, err := OptionalConfigFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(missing) != 0 {
			t.Fatalf("missing = %v, want nil", missing)
		}
		if cfg.NotionToken != "tok-123" {
			t.Errorf("NotionToken = %q, want %q", cfg.NotionToken, "tok-123")
		}
	})

	t.Run("NOTION_MASTER_CARDGROUP_NAME with whitespace is trimmed", func(t *testing.T) {
		setNotionEnv(t, map[string]string{"NOTION_MASTER_CARDGROUP_NAME": "  Master Deck  "})
		cfg, missing, err := OptionalConfigFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(missing) != 0 {
			t.Fatalf("missing = %v, want empty", missing)
		}
		if cfg.HandlerConfig.MasterCardgroupName != "Master Deck" {
			t.Errorf("MasterCardgroupName = %q, want %q", cfg.HandlerConfig.MasterCardgroupName, "Master Deck")
		}
	})

	t.Run("NOTION_PAGE_IDS entries with surrounding whitespace are trimmed", func(t *testing.T) {
		setNotionEnv(t, map[string]string{"NOTION_PAGE_IDS": "page-1, page-2 ,page-3"})
		cfg, missing, err := OptionalConfigFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(missing) != 0 {
			t.Fatalf("missing = %v, want empty", missing)
		}
		want := []string{"page-1", "page-2", "page-3"}
		if !reflect.DeepEqual(cfg.HandlerConfig.PageIDs, want) {
			t.Errorf("PageIDs = %v, want %v", cfg.HandlerConfig.PageIDs, want)
		}
	})
}

func TestOptionalConfigFromEnv_MissingListsBlankVariablesInOrder(t *testing.T) {
	names := []string{"NOTION_TOKEN", "NOTION_PAGE_IDS", "NOTION_MASTER_CARDGROUP_NAME", "NOTION_SYNC_TOKEN"}
	states := []string{"value", " \t ", ""}
	for combination := range 3 * 3 * 3 * 3 {
		index := combination
		var want []string
		values := make(map[string]string)
		for _, name := range names {
			state := index % len(states)
			index /= len(states)
			values[name] = states[state]
			if state != 0 {
				want = append(want, name)
			}
		}
		setNotionEnv(t, values)
		cfg, missing, err := OptionalConfigFromEnv()
		if err != nil {
			t.Fatalf("env %q: unexpected error: %v", values, err)
		}
		if !slices.Equal(missing, want) {
			t.Fatalf("env %q: missing = %v, want %v", values, missing, want)
		}
		if len(missing) > 0 && !reflect.DeepEqual(cfg, EnvConfig{}) {
			t.Fatalf("env %q: cfg = %+v, want zero value", values, cfg)
		}
	}
}

func TestSplitCSV_Property_ReturnsWordsInOrder(t *testing.T) {
	t.Parallel()
	words := rapid.SliceOfN(rapid.StringMatching("[a-z0-9-]{1,8}"), 0, 6)
	whitespace := rapid.StringMatching("[ \t]{0,3}")
	rapid.Check(t, func(t *rapid.T) {
		want := words.Draw(t, "words")
		var parts []string
		for i := range len(want) + 1 {
			for range rapid.IntRange(0, 2).Draw(t, "empty segments") {
				parts = append(parts, "")
			}
			if i < len(want) {
				parts = append(parts, whitespace.Draw(t, "before")+want[i]+whitespace.Draw(t, "after"))
			}
		}
		input := strings.Join(parts, ",")
		if got := splitCSV(input); !slices.Equal(got, want) {
			t.Fatalf("splitCSV(%q) = %q, want %q", input, got, want)
		}
	})
}
