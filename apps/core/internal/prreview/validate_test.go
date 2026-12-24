package prreview

import (
	"strings"
	"testing"
)

func TestValidateURL(t *testing.T) {
	for _, ok := range []string{
		"https://github.com/octo/repo/pull/7",
		"https://github.com/a/b.c_d-e/pull/123456789",
		"https://github.com/Octo-Cat/.github/pull/1",
	} {
		if err := ValidateURL(ok); err != nil {
			t.Errorf("rejected %q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", "http://github.com/octo/repo/pull/7", "https://github.com/octo/repo/pull/7/",
		"https://github.com/octo/repo/pull/7/files", "https://github.com/octo/repo/pull/7?x=1",
		"https://github.com/octo/repo/pull/7#c", "https://github.com/octo/repo/pull/0",
		"https://github.com/octo/repo/pull/07", "https://github.com/octo/repo/pull/1234567890",
		"https://github.com/octo/repo/pull/-1", "https://github.com/octo/repo/issues/7",
		"https://GitHub.com/octo/repo/pull/7", "https://github.com:443/octo/repo/pull/7",
		"https://user@github.com/octo/repo/pull/7", "https://github.com.evil.test/octo/repo/pull/7",
		"https://github.com/octo/repo/pull/7\n", " https://github.com/octo/repo/pull/7",
		"https://github.com/octo/../pull/7", "https://github.com/octo/./pull/7",
		"https://github.com//repo/pull/7", "https://github.com/-octo/repo/pull/7",
		"https://github.com/octo/re po/pull/7", "https://github.com/octo/repo/pull/7\u202e",
		"https://github.com/octo/repo/pull/%37", "https://github.com/octo/" + strings.Repeat("r", 101) + "/pull/7",
		"https://github.com/octo/repo/pull/7 --web", "-https://github.com/octo/repo/pull/7",
	} {
		if err := ValidateURL(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestValidateCredential(t *testing.T) {
	for _, ok := range []string{"", "op://Private/GitHub/token", "op://Dev Team/gh.token-1/credential"} {
		if err := ValidateCredential(ok); err != nil {
			t.Errorf("rejected %q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"ghp_abcdefghijklmnopqrstuvwxyz0123456789", "op://", "op://vault", "op://vault/item",
		"op://vault/item/field/extra", "op://vault/item/field?attribute=otp", "op://vault//field",
		"op://vault/item/field ", "op:// vault/item/field", "op://vault/item/fie\nld", "OP://vault/item/field",
		"op://vault/item/$(id)", "op://vault/item/`id`", "op://va;ult/item/field", "op://vault/item/" + strings.Repeat("f", 200),
		" op://vault/item/field", "-op://vault/item/field", "op://-vault/item/field",
	} {
		if err := ValidateCredential(bad); err == nil {
			t.Errorf("accepted %q", bad)
		} else if trimmed := strings.TrimSpace(bad); !strings.HasPrefix("op://vault/item/field", trimmed) && strings.Contains(err.Error(), trimmed) {
			t.Errorf("error echoes the reference: %v", err)
		}
	}
}
