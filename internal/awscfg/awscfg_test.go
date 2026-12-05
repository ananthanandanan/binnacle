package awscfg

import (
	"context"
	"testing"
)

func TestRegion(t *testing.T) {
	ctx := context.Background()
	if got := Region(ctx); got != "" {
		t.Errorf("Region of a plain context = %q, want empty", got)
	}
	if WithRegion(ctx, "") != ctx {
		t.Error("WithRegion with no region should return ctx unchanged")
	}
	if got := Region(WithRegion(ctx, "us-west-2")); got != "us-west-2" {
		t.Errorf("Region = %q, want us-west-2", got)
	}
}
