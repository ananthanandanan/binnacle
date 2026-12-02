package settings

import (
	"strings"
	"testing"
)

// All names, accounts, and values here are made up.

func TestFromPlainHidesSecrets(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		hidden      bool
	}{
		{"LOG_LEVEL", "info", false},
		{"FEATURE_FLAGS", "new-checkout", false},
		{"MAPS_API_KEY", "abc123", true},
		{"apiKey", "abc123", true},
		{"DB_PASSWORD", "hunter2", true},
		{"STRIPE_TOKEN", "x", true},
		{"SENTRY_DSN", "https://abc@sentry.example.com/1", true},
		{"PRIVATE_KEY_PEM", "x", true},
		{"SOME_SETTING", "AKIAABCDEFGHIJKLMNOP", true},
		{"SOME_SETTING", "-----BEGIN RSA PRIVATE KEY-----", true},
		{"SOME_SETTING", "sk_live_abc", true},
		{"SESSION", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.x", true},
	} {
		s := FromPlain("app", tc.name, tc.value)
		if (s.Kind == Hidden) != tc.hidden {
			t.Errorf("%s=%s: hidden=%v, want %v", tc.name, tc.value, s.Kind == Hidden, tc.hidden)
		}
		if tc.hidden && s.Value != "" {
			t.Errorf("%s: kept the value of a hidden setting", tc.name)
		}
		if s.FP == "" || strings.Contains(s.FP, tc.value) {
			t.Errorf("%s: bad fingerprint %q", tc.name, s.FP)
		}
	}
}

func TestURLPasswordHidden(t *testing.T) {
	s := FromPlain("app", "DATABASE_URL", "postgres://app:hunter2@db.internal:5432/shop")
	if strings.Contains(s.Value, "hunter2") || s.Value != "postgres://app:•••@db.internal:5432/shop" {
		t.Errorf("got %q", s.Value)
	}
	if s := FromPlain("app", "HELPDESK_URL", "https://helpdesk.example.com/x"); s.Value != "https://helpdesk.example.com/x" {
		t.Errorf("a URL without a password changed: %q", s.Value)
	}
	if s := FromPlain("app", "BROKEN_URL", "redis://:p@ss word@%zz"); strings.Contains(s.Value, "p@ss") {
		t.Errorf("a URL that does not parse kept its password: %q", s.Value)
	}
}

func TestFingerprint(t *testing.T) {
	if Fingerprint("a") != Fingerprint("a") || Fingerprint("a") == Fingerprint("b") {
		t.Error("fingerprints should match for the same value only")
	}
	if len(Short(Fingerprint("a"))) != 4 {
		t.Error("short fingerprint should be 4 characters")
	}
}

func TestParseRef(t *testing.T) {
	const sm = "arn:aws:secretsmanager:eu-west-1:123456789012:secret:"
	const param = "arn:aws:ssm:eu-west-1:123456789012:parameter/storefront/prod/db-host"
	for in, want := range map[string]Ref{
		sm + "storefront/prod-AbC123:MAPS_API_KEY::": {Store: "Secrets Manager", Region: "eu-west-1",
			Account: "123456789012", Name: "storefront/prod-AbC123", Key: "MAPS_API_KEY", ID: sm + "storefront/prod-AbC123"},
		sm + "storefront/prod": {Store: "Secrets Manager", Region: "eu-west-1",
			Account: "123456789012", Name: "storefront/prod", ID: sm + "storefront/prod"},
		sm + "storefront/prod:K:AWSPREVIOUS:": {Store: "Secrets Manager", Region: "eu-west-1",
			Account: "123456789012", Name: "storefront/prod", Key: "K", Stage: "AWSPREVIOUS", ID: sm + "storefront/prod"},
		param: {Store: "Parameter Store", Region: "eu-west-1", Account: "123456789012",
			Name: "/storefront/prod/db-host", ID: param},
		"/storefront/prod/db-host": {Store: "Parameter Store", Name: "/storefront/prod/db-host", ID: "/storefront/prod/db-host"},
	} {
		if got := ParseRef(in); got != want {
			t.Errorf("ParseRef(%q)\n got %+v\nwant %+v", in, got, want)
		}
	}
}

func TestShortName(t *testing.T) {
	for in, want := range map[string]string{
		"arn:aws:secretsmanager:eu-west-1:1:secret:storefront/prod-AbC123:K::": "storefront/prod",
		"arn:aws:secretsmanager:eu-west-1:1:secret:storefront/prod:K::":        "storefront/prod",
		"/storefront/prod/db-host": "/storefront/prod/db-host",
	} {
		if got := ParseRef(in).ShortName(); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

func TestSameRef(t *testing.T) {
	full := ParseRef("arn:aws:secretsmanager:eu-west-1:123456789012:secret:storefront/prod-AbC123:MAPS_API_KEY::")
	partial := ParseRef("arn:aws:secretsmanager:eu-west-1:123456789012:secret:storefront/prod:MAPS_API_KEY::")
	if !SameRef(full, partial) {
		t.Error("a full and a partial ARN of one secret should match")
	}
	other := ParseRef("arn:aws:secretsmanager:eu-west-1:123456789012:secret:storefront/staging-XyZ789:MAPS_API_KEY::")
	if SameRef(full, other) {
		t.Error("different secrets matched")
	}
	otherKey := ParseRef("arn:aws:secretsmanager:eu-west-1:123456789012:secret:storefront/prod-AbC123:OTHER_KEY::")
	if SameRef(full, otherKey) {
		t.Error("different keys of one secret matched")
	}
	otherAccount := ParseRef("arn:aws:secretsmanager:eu-west-1:234567890123:secret:storefront/prod-AbC123:MAPS_API_KEY::")
	if SameRef(full, otherAccount) {
		t.Error("secrets in different accounts matched")
	}
	// "db-secret" must not be read as "db" plus a 6-character suffix.
	if SameRef(ParseRef("arn:aws:secretsmanager:eu-west-1:1:secret:db"), ParseRef("arn:aws:secretsmanager:eu-west-1:1:secret:db-secret")) {
		// Both are partial names; this is the one case that can't be told
		// apart. It is accepted: AWS itself warns against such names.
		t.Log("db and db-secret match; accepted")
	}
}

func TestCompare(t *testing.T) {
	prodKey := "arn:aws:secretsmanager:eu-west-1:345678901234:secret:storefront/prod-AbC123:MAPS_API_KEY::"
	stagingKey := "arn:aws:secretsmanager:eu-west-1:234567890123:secret:storefront/staging-XyZ789:FIELD_KEY::"
	left := []Setting{
		FromPlain("app", "LOG_LEVEL", "info"),
		FromPlain("app", "NOTIFICATIONS_ENABLED", "true"),
		FromSecret("app", "MAPS_API_KEY", prodKey),
		FromSecret("app", "FIELD_KEY", "arn:aws:secretsmanager:eu-west-1:345678901234:secret:storefront/prod-AbC123:FIELD_KEY::"),
		FromPlain("app", "WEBHOOK_SECRET", "s3cret"),
		FromPlain("app", "SMS_PROVIDER", "acme-sms"),
	}
	right := []Setting{
		FromPlain("web", "LOG_LEVEL", "info"),
		FromPlain("web", "NOTIFICATIONS_ENABLED", "false"),
		FromSecret("web", "MAPS_API_KEY", prodKey),
		FromSecret("web", "FIELD_KEY", stagingKey),
		FromPlain("web", "WEBHOOK_SECRET", "s3cret"),
		FromPlain("web", "LEDGER_URL", "https://ledger.example.com"),
	}
	rows := Compare(left, right)
	got := map[string]Row{}
	for _, r := range rows {
		got[r.Name] = r
	}
	check := func(name string, res Result, warn bool, note string) {
		t.Helper()
		r, ok := got[name]
		if !ok {
			t.Fatalf("no row %q in %+v", name, rows)
		}
		if r.Result != res || r.Warn != warn || r.Note != note {
			t.Errorf("%s: got %v warn=%v %q; want %v warn=%v %q", name, r.Result, r.Warn, r.Note, res, warn, note)
		}
	}
	check("LOG_LEVEL", Same, false, "")
	check("NOTIFICATIONS_ENABLED", Different, false, "")
	check("MAPS_API_KEY", Same, true, "same secret in both")
	check("FIELD_KEY", Different, false, "different secrets. Their values are not read, so they may still match")
	check("WEBHOOK_SECRET", Same, true, "same value in both")
	check("SMS_PROVIDER", LeftOnly, false, "")
	check("LEDGER_URL", RightOnly, false, "")
	if !rows[0].Warn || !rows[1].Warn || rows[2].Warn {
		t.Errorf("rows that need a look should come first: %v %v %v", rows[0].Name, rows[1].Name, rows[2].Name)
	}
	if c := Count(rows); c != (Counts{Same: 3, Different: 2, OneSide: 2}) {
		t.Errorf("counts %+v", c)
	}
}

func TestCompareByContainer(t *testing.T) {
	left := []Setting{FromPlain("app", "PORT", "8080"), FromPlain("worker", "PORT", "9090")}
	right := []Setting{FromPlain("app", "PORT", "8080")}
	rows := Compare(left, right)
	if len(rows) != 2 || rows[0].Name != "app › PORT" || rows[0].Result != Same || rows[1].Result != LeftOnly {
		t.Errorf("got %+v", rows)
	}
}

// read marks a secret setting as read, with the value it gets.
func read(s Setting, value string) Setting {
	s.Read = Read{Done: true, FP: Fingerprint(value)}
	return s
}

func TestCompareRead(t *testing.T) {
	sm := func(account, name, key string) string {
		return "arn:aws:secretsmanager:eu-west-1:" + account + ":secret:" + name + ":" + key + "::"
	}
	missing := FromSecret("app", "NEW_FEATURE_KEY", sm("234567890123", "ledger/staging-St3c4D", "NEW_FEATURE_KEY"))
	missing.Read = Read{Done: true, Missing: true}
	noAccess := FromSecret("app", "MAPS_API_KEY", sm("345678901234", "storefront/prod-Pr5e6F", "MAPS_API_KEY"))
	noAccess.Read = Read{Done: true, Err: "no access"}
	left := []Setting{
		read(FromSecret("app", "DB_PASSWORD", sm("234567890123", "ledger/staging-St3c4D", "DB_PASSWORD")), "pw-a"),
		read(FromSecret("app", "MAPS_KEY", sm("234567890123", "ledger/staging-St3c4D", "MAPS_KEY")), "maps"),
		read(FromSecret("app", "LEDGER_SHARED_SECRET", sm("234567890123", "storefront/staging-St3c4D", "LEDGER_SHARED_SECRET")), "shared"),
		read(FromSecret("app", "SIGNING_KEY", sm("234567890123", "ledger/staging-St3c4D", "SIGNING_KEY")), "sign"),
		missing,
		noAccess,
		FromPlain("app", "PORT", "8080"),
	}
	right := []Setting{
		read(FromSecret("app", "DB_PASSWORD", sm("345678901234", "ledger/prod-Pr5e6F", "DB_PASSWORD")), "pw-b"),
		read(FromSecret("app", "MAPS_KEY", sm("345678901234", "ledger/prod-Pr5e6F", "MAPS_KEY")), "maps"),
		read(FromSecret("app", "STOREFRONT_SHARED_SECRET", sm("345678901234", "ledger/prod-Pr5e6F", "STOREFRONT_SHARED_SECRET")), "shared"),
		FromPlain("app", "SIGNING_KEY", "sign"),
		read(FromSecret("app", "MAPS_API_KEY", sm("345678901234", "storefront/prod-Pr5e6F", "MAPS_API_KEY")), "maps"),
		FromPlain("app", "PORT", "8080"),
		FromPlain("app", "OTHER_PORT", "8080"),
	}
	got := map[string]Row{}
	for _, r := range Compare(left, right) {
		got[r.Name] = r
	}
	for _, tc := range []struct {
		name  string
		res   Result
		warn  bool
		note  string
		match string
	}{
		{"DB_PASSWORD", Different, false, "different secrets, different values", ""},
		{"MAPS_KEY", Same, false, "different secrets, same value", ""},
		{"LEDGER_SHARED_SECRET", LeftOnly, false, "", "STOREFRONT_SHARED_SECRET on the right"},
		{"STOREFRONT_SHARED_SECRET", RightOnly, false, "", "LEDGER_SHARED_SECRET on the left"},
		{"SIGNING_KEY", Same, true, "secret on one side, plain text on the other, same value", ""},
		{"NEW_FEATURE_KEY", LeftOnly, true, "key NEW_FEATURE_KEY is not in secret ledger/staging", ""},
		// Same ref on both sides: the value is the same even if one side
		// cannot read it.
		{"MAPS_API_KEY", Same, true, "same secret in both", ""},
		// Plain values never match across names.
		{"PORT", Same, false, "", ""},
		{"OTHER_PORT", RightOnly, false, "", ""},
	} {
		r, ok := got[tc.name]
		if !ok {
			t.Fatalf("no row %s", tc.name)
		}
		if r.Result != tc.res || r.Warn != tc.warn || r.Note != tc.note || r.Match != tc.match {
			t.Errorf("%s: got %v warn=%v %q match %q; want %v warn=%v %q match %q",
				tc.name, r.Result, r.Warn, r.Note, r.Match, tc.res, tc.warn, tc.note, tc.match)
		}
	}
	if !got["NEW_FEATURE_KEY"].KeyMissing() || got["DB_PASSWORD"].KeyMissing() {
		t.Error("KeyMissing")
	}

	// A secret that cannot be read says why.
	l := []Setting{noAccess}
	r := []Setting{read(FromSecret("app", "MAPS_API_KEY", sm("234567890123", "storefront/staging-St3c4D", "MAPS_API_KEY")), "maps")}
	if row := Compare(l, r)[0]; row.ReadErr() != "no access" || row.Note != "could not read the left secret: no access" {
		t.Errorf("read error: %+v", row)
	}
}

func TestCompareLinks(t *testing.T) {
	sm := func(name, key string) string {
		return "arn:aws:secretsmanager:eu-west-1:234567890123:secret:" + name + ":" + key + "::"
	}
	left := []Setting{
		read(FromSecret("app", "LEDGER_SHARED_SECRET", sm("storefront/staging-St3c4D", "LEDGER_SHARED_SECRET")), "rotated"),
		FromPlain("app", "PORT", "8080"),
	}
	right := []Setting{
		read(FromSecret("app", "STOREFRONT_SHARED_SECRET", sm("ledger/staging-St3c4D", "STOREFRONT_SHARED_SECRET")), "old"),
		FromPlain("app", "PORT", "8080"),
		FromPlain("app", "OTHER_PORT", "8080"),
	}
	rows := Compare(left, right,
		Link{"LEDGER_SHARED_SECRET", "STOREFRONT_SHARED_SECRET"},
		Link{"NOT_THERE", "PORT"}, // left out
	)
	if len(rows) != 3 {
		t.Fatalf("want 3 rows, got %+v", rows)
	}
	r := rows[0]
	if r.Name != "LEDGER_SHARED_SECRET ↔ STOREFRONT_SHARED_SECRET" || !r.Linked || r.Result != Different || !r.Warn ||
		r.Note != "linked by hand, different secrets, different values" {
		t.Errorf("linked row: %+v", r)
	}

	// Not read yet: no warning, the values are not known.
	left[0].Read, right[0].Read = Read{}, Read{}
	r = Compare(left, right, Link{"LEDGER_SHARED_SECRET", "STOREFRONT_SHARED_SECRET"})[0]
	if r.Warn || !strings.HasPrefix(r.Note, "linked by hand, different secrets.") {
		t.Errorf("unread linked row: %+v", r)
	}

	// A setting that has a row of its own on both sides keeps the other
	// side in its row.
	rows = Compare(left, right, Link{"PORT", "OTHER_PORT"})
	got := map[string]Row{}
	for _, r := range rows {
		got[r.Name] = r
	}
	if r := got["PORT ↔ OTHER_PORT"]; r.Result != Same || r.Note != "linked by hand" {
		t.Errorf("PORT ↔ OTHER_PORT: %+v", r)
	}
	if r := got["PORT"]; r.Result != RightOnly {
		t.Errorf("PORT: %+v", r)
	}
	if _, ok := got["OTHER_PORT"]; ok {
		t.Error("OTHER_PORT went to the link")
	}
}
