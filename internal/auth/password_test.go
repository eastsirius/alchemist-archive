package auth

import "testing"

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("password123")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if hash == "password123" {
		t.Fatal("密码不能以明文保存")
	}
	if !VerifyPassword(hash, "password123") {
		t.Fatal("正确密码校验失败")
	}
	if VerifyPassword(hash, "password124") {
		t.Fatal("错误密码不应通过校验")
	}
	if VerifyPassword("not-a-hash", "password123") {
		t.Fatal("非法哈希不应通过校验")
	}
	if VerifyPassword("", "password123") {
		t.Fatal("空哈希不应通过校验")
	}
}

func TestTokenAndCSRF(t *testing.T) {
	raw, hash, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken() error = %v", err)
	}
	if raw == "" || hash == "" {
		t.Fatal("令牌不能为空")
	}
	if hash != HashToken(raw) {
		t.Fatal("令牌哈希不一致")
	}
	raw2, _, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken() error = %v", err)
	}
	if raw == raw2 {
		t.Fatal("两次生成的令牌不应相同")
	}

	csrf, err := RandomCSRFToken()
	if err != nil {
		t.Fatalf("RandomCSRFToken() error = %v", err)
	}
	if csrf == "" {
		t.Fatal("CSRF 令牌不能为空")
	}
}
