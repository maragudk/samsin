package main

import (
	"context"
	"fmt"
)

func experiment(_ context.Context, _ *lab, exp string, _ []string, _ string, _ []string, _ string) error {
	return fmt.Errorf("no experiment %q", exp)
}
