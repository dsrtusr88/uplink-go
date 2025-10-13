package httpserver

import "testing"

func TestGroupDefaultSectionFromExampleConfig(t *testing.T) {
	sections, err := parseUploadAssistantExampleConfig()
	if err != nil {
		t.Fatalf("parse example config: %v", err)
	}
	var defaultSection *uploadAssistantBuilderSection
	for i := range sections {
		if sections[i].Label == "DEFAULT" {
			defaultSection = &sections[i]
			break
		}
	}
	if defaultSection == nil {
		t.Fatalf("DEFAULT section not found")
	}
	if len(defaultSection.Entries) != 0 {
		t.Fatalf("expected DEFAULT entries to be grouped into subsections")
	}
	requireSubsectionHas := func(name, key string) {
		t.Helper()
		subsection := findSubsection(defaultSection, name)
		if subsection == nil {
			t.Fatalf("subsection %q not found", name)
		}
		if !subsectionHasKey(subsection, key) {
			t.Fatalf("expected key %q within subsection %q", key, name)
		}
	}

	requireSubsectionHas("Basic preferences", "update_notification")
	requireSubsectionHas("Metadata & discovery APIs", "tmdb_api")
	requireSubsectionHas("Image hosting", "img_host_1")
	requireSubsectionHas("Screenshots & visuals", "screens")
	requireSubsectionHas("Automation & clients", "mkbrr")
	requireSubsectionHas("Search & request checks", "check_predb")
}

func findSubsection(section *uploadAssistantBuilderSection, name string) *uploadAssistantBuilderSubsection {
	for i := range section.Subsections {
		if section.Subsections[i].Name == name {
			return &section.Subsections[i]
		}
	}
	return nil
}

func subsectionHasKey(subsection *uploadAssistantBuilderSubsection, key string) bool {
	for _, entry := range subsection.Entries {
		if entry.Key == key {
			return true
		}
	}
	return false
}
