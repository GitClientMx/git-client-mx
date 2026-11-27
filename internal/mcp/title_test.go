package mcp

import "testing"

func TestTitleOf(t *testing.T) {
	cases := []struct {
		tool Tool
		want string
	}{
		{Tool{Name: "get_status"}, "Get status"},
		{Tool{Name: "push"}, "Push"},
		{Tool{Name: "get_status", Title: "Status of the repository"}, "Status of the repository"},
		{Tool{}, ""},
	}

	for _, item := range cases {
		if got := titleOf(item.tool); got != item.want {
			t.Errorf("titleOf(%q, %q) = %q, want %q", item.tool.Name, item.tool.Title, got, item.want)
		}
	}
}
