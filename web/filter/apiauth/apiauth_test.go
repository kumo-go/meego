package apiauth

import (
	"net/url"
	"testing"
)

func TestSignature(t *testing.T) {
	appsecret := "melon secret"
	method := "GET"
	RequestURL := "http://localhost/test/url"
	params := make(url.Values)
	params.Add("arg1", "hello")
	params.Add("arg2", "melon")

	signature := "tsYeKz+xQQ7hX6s6+9DycLWQHGZpgprFNw+M0q8jhG8="
	if Signature(appsecret, method, params, RequestURL) != signature {
		t.Error("Signature error")
	}
}
