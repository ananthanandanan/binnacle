package settings

import "testing"

// All names and values here are made up.

func TestAcross(t *testing.T) {
	sm := func(name, key string) string {
		return "arn:aws:secretsmanager:eu-west-1:123456789012:secret:" + name + ":" + key + "::"
	}
	missing := FromSecret("app", "NEW_FEATURE_KEY", sm("ledger/staging-St3c4D", "NEW_FEATURE_KEY"))
	missing.Read = Read{Done: true, Missing: true}
	dev := []Setting{FromPlain("app", "APP_ENV", "dev"), FromPlain("app", "LOG_LEVEL", "debug"), FromPlain("app", "PORT", "8080"),
		read(FromSecret("app", "SHARED", sm("s/dev-Dv1a2B", "SHARED")), "one")}
	staging := []Setting{FromPlain("web", "APP_ENV", "staging"), FromPlain("web", "LOG_LEVEL", "info"), FromPlain("web", "PORT", "8080"),
		read(FromSecret("web", "SHARED", sm("s/staging-St3c4D", "SHARED")), "rotated"), missing}
	prod := []Setting{FromPlain("app", "APP_ENV", "prod"), FromPlain("app", "LOG_LEVEL", "info"), FromPlain("app", "PORT", "8080"),
		read(FromSecret("app", "SHARED", sm("s/prod-Pr5e6F", "SHARED")), "one"),
		FromSecret("app", "UNREAD", sm("s/prod-Pr5e6F", "UNREAD"))}
	rows := Across([][]Setting{dev, staging, prod})
	got := map[string]Spread{}
	for _, r := range rows {
		got[r.Name] = r
	}
	letters := func(sp Spread) string {
		s := ""
		for _, g := range sp.Groups {
			s += Letter(g)
		}
		return s
	}
	for _, tc := range []struct {
		name, letters string
		same, need    bool
		most          int
	}{
		{"LOG_LEVEL", "ABB", false, true, 1},
		// Different everywhere is normal: one value per environment.
		{"APP_ENV", "ABC", false, false, 0},
		{"PORT", "AAA", true, false, 0},
		{"SHARED", "ABA", false, true, 0},
		{"NEW_FEATURE_KEY", "–?–", false, true, Unknown},
		{"UNREAD", "––?", false, false, Unknown},
	} {
		sp := got[tc.name]
		if letters(sp) != tc.letters || sp.Same != tc.same || sp.Need != tc.need || sp.Most != tc.most {
			t.Errorf("%s: %s same=%v need=%v most=%d; want %s same=%v need=%v most=%d",
				tc.name, letters(sp), sp.Same, sp.Need, sp.Most, tc.letters, tc.same, tc.need, tc.most)
		}
	}
	if rows[0].Name != "NEW_FEATURE_KEY" || rows[len(rows)-1].Name != "UNREAD" {
		t.Errorf("a missing key comes first, then rows that need a look: %s … %s", rows[0].Name, rows[len(rows)-1].Name)
	}
}
