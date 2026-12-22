// Copyright (C) 2026 Kumo inc. and its affiliates. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package config

import (
	"net/http"

	"github.com/kumo-go/meego/web/context"
)

// Config is the main application configuration.
type Config struct {
	// AppName is the application name.
	AppName string `mapstructure:"app_name" json:"app_name" yaml:"app_name" toml:"app_name"`

	// RunMode is the application running mode: dev, test or prod.
	RunMode string `mapstructure:"run_mode" json:"run_mode" yaml:"run_mode" toml:"run_mode"`

	// RouterCaseSensitive controls whether router paths are case-sensitive.
	RouterCaseSensitive bool `mapstructure:"router_case_sensitive" json:"router_case_sensitive" yaml:"router_case_sensitive" toml:"router_case_sensitive"`

	// RecoverPanic controls whether panics are recovered during HTTP requests.
	RecoverPanic bool `mapstructure:"recover_panic" json:"recover_panic" yaml:"recover_panic" toml:"recover_panic"`

	// CopyRequestBody controls whether the request body is copied.
	CopyRequestBody bool `mapstructure:"copy_request_body" json:"copy_request_body" yaml:"copy_request_body" toml:"copy_request_body"`

	// EnableGzip enables gzip compression for static resources.
	EnableGzip bool `mapstructure:"enable_gzip" json:"enable_gzip" yaml:"enable_gzip" toml:"enable_gzip"`

	// EnableErrorsShow controls whether error messages are exposed.
	EnableErrorsShow bool `mapstructure:"enable_errors_show" json:"enable_errors_show" yaml:"enable_errors_show" toml:"enable_errors_show"`

	// EnableErrorsRender controls whether errors are rendered as pages.
	EnableErrorsRender bool `mapstructure:"enable_errors_render" json:"enable_errors_render" yaml:"enable_errors_render" toml:"enable_errors_render"`

	// ServerName is the application server name.
	ServerName string `mapstructure:"server_name" json:"server_name" yaml:"server_name" toml:"server_name"`

	// RecoverFunc is the runtime panic recovery callback.
	RecoverFunc func(*context.Context, *Config) `mapstructure:"-" json:"-" yaml:"-" toml:"-"`

	// MaxMemory is the maximum in-memory request body size.
	MaxMemory int64 `mapstructure:"max_memory" json:"max_memory" yaml:"max_memory" toml:"max_memory"`

	// MaxUploadSize is the maximum upload size.
	MaxUploadSize int64 `mapstructure:"max_upload_size" json:"max_upload_size" yaml:"max_upload_size" toml:"max_upload_size"`

	// Listen contains socket and HTTP protocol configuration.
	Listen Listen `mapstructure:"listen" json:"listen" yaml:"listen" toml:"listen"`

	// WebConfig contains web-related configuration.
	WebConfig WebConfig `mapstructure:"web" json:"web" yaml:"web" toml:"web"`

	// Log contains logging configuration.
	Log LogConfig `mapstructure:"log" json:"log" yaml:"log" toml:"log"`
}

// Listen holds HTTP, HTTPS and socket listener configuration.
type Listen struct {
	Graceful bool `mapstructure:"graceful" json:"graceful" yaml:"graceful" toml:"graceful"`

	ListenTCP4 bool `mapstructure:"listen_tcp4" json:"listen_tcp4" yaml:"listen_tcp4" toml:"listen_tcp4"`

	EnableHTTP bool `mapstructure:"enable_http" json:"enable_http" yaml:"enable_http" toml:"enable_http"`

	AutoTLS bool `mapstructure:"auto_tls" json:"auto_tls" yaml:"auto_tls" toml:"auto_tls"`

	EnableHTTPS bool `mapstructure:"enable_https" json:"enable_https" yaml:"enable_https" toml:"enable_https"`

	EnableMutualHTTPS bool `mapstructure:"enable_mutual_https" json:"enable_mutual_https" yaml:"enable_mutual_https" toml:"enable_mutual_https"`

	EnableAdmin bool `mapstructure:"enable_admin" json:"enable_admin" yaml:"enable_admin" toml:"enable_admin"`

	EnableFcgi bool `mapstructure:"enable_fcgi" json:"enable_fcgi" yaml:"enable_fcgi" toml:"enable_fcgi"`

	EnableStdIo bool `mapstructure:"enable_std_io" json:"enable_std_io" yaml:"enable_std_io" toml:"enable_std_io"`

	ServerTimeOut int64 `mapstructure:"server_timeout" json:"server_timeout" yaml:"server_timeout" toml:"server_timeout"`

	HTTPAddr string `mapstructure:"http_addr" json:"http_addr" yaml:"http_addr" toml:"http_addr"`

	HTTPPort int `mapstructure:"http_port" json:"http_port" yaml:"http_port" toml:"http_port"`

	Domains []string `mapstructure:"domains" json:"domains" yaml:"domains" toml:"domains"`

	TLSCacheDir string `mapstructure:"tls_cache_dir" json:"tls_cache_dir" yaml:"tls_cache_dir" toml:"tls_cache_dir"`

	HTTPSAddr string `mapstructure:"https_addr" json:"https_addr" yaml:"https_addr" toml:"https_addr"`

	HTTPSPort int `mapstructure:"https_port" json:"https_port" yaml:"https_port" toml:"https_port"`

	HTTPSCertFile string `mapstructure:"https_cert_file" json:"https_cert_file" yaml:"https_cert_file" toml:"https_cert_file"`

	HTTPSKeyFile string `mapstructure:"https_key_file" json:"https_key_file" yaml:"https_key_file" toml:"https_key_file"`

	TrustCaFile string `mapstructure:"trust_ca_file" json:"trust_ca_file" yaml:"trust_ca_file" toml:"trust_ca_file"`

	AdminAddr string `mapstructure:"admin_addr" json:"admin_addr" yaml:"admin_addr" toml:"admin_addr"`

	AdminPort int `mapstructure:"admin_port" json:"admin_port" yaml:"admin_port" toml:"admin_port"`

	ClientAuth int `mapstructure:"client_auth" json:"client_auth" yaml:"client_auth" toml:"client_auth"`
}

// WebConfig holds web-related configuration.
type WebConfig struct {
	AutoRender bool `mapstructure:"auto_render" json:"auto_render" yaml:"auto_render" toml:"auto_render"`

	EnableDocs bool `mapstructure:"enable_docs" json:"enable_docs" yaml:"enable_docs" toml:"enable_docs"`

	EnableXSRF bool `mapstructure:"enable_xsrf" json:"enable_xsrf" yaml:"enable_xsrf" toml:"enable_xsrf"`

	DirectoryIndex bool `mapstructure:"directory_index" json:"directory_index" yaml:"directory_index" toml:"directory_index"`

	FlashName string `mapstructure:"flash_name" json:"flash_name" yaml:"flash_name" toml:"flash_name"`

	FlashSeparator string `mapstructure:"flash_separator" json:"flash_separator" yaml:"flash_separator" toml:"flash_separator"`

	StaticDir map[string]string `mapstructure:"static_dir" json:"static_dir" yaml:"static_dir" toml:"static_dir"`

	StaticExtensionsToGzip []string `mapstructure:"static_extensions_to_gzip" json:"static_extensions_to_gzip" yaml:"static_extensions_to_gzip" toml:"static_extensions_to_gzip"`

	StaticCacheFileSize int `mapstructure:"static_cache_file_size" json:"static_cache_file_size" yaml:"static_cache_file_size" toml:"static_cache_file_size"`

	StaticCacheFileNum int `mapstructure:"static_cache_file_num" json:"static_cache_file_num" yaml:"static_cache_file_num" toml:"static_cache_file_num"`

	TemplateLeft string `mapstructure:"template_left" json:"template_left" yaml:"template_left" toml:"template_left"`

	TemplateRight string `mapstructure:"template_right" json:"template_right" yaml:"template_right" toml:"template_right"`

	ViewsPath string `mapstructure:"views_path" json:"views_path" yaml:"views_path" toml:"views_path"`

	CommentRouterPath string `mapstructure:"comment_router_path" json:"comment_router_path" yaml:"comment_router_path" toml:"comment_router_path"`

	XSRFKey string `mapstructure:"xsrf_key" json:"xsrf_key" yaml:"xsrf_key" toml:"xsrf_key"`

	XSRFExpire int `mapstructure:"xsrf_expire" json:"xsrf_expire" yaml:"xsrf_expire" toml:"xsrf_expire"`

	Session SessionConfig `mapstructure:"session" json:"session" yaml:"session" toml:"session"`
}

// SessionConfig holds session-related configuration.
type SessionConfig struct {
	SessionOn bool `mapstructure:"session_on" json:"session_on" yaml:"session_on" toml:"session_on"`

	SessionAutoSetCookie bool `mapstructure:"session_auto_set_cookie" json:"session_auto_set_cookie" yaml:"session_auto_set_cookie" toml:"session_auto_set_cookie"`

	SessionDisableHTTPOnly bool `mapstructure:"session_disable_http_only" json:"session_disable_http_only" yaml:"session_disable_http_only" toml:"session_disable_http_only"`

	SessionEnableSidInHTTPHeader bool `mapstructure:"session_enable_sid_in_http_header" json:"session_enable_sid_in_http_header" yaml:"session_enable_sid_in_http_header" toml:"session_enable_sid_in_http_header"`

	SessionEnableSidInURLQuery bool `mapstructure:"session_enable_sid_in_url_query" json:"session_enable_sid_in_url_query" yaml:"session_enable_sid_in_url_query" toml:"session_enable_sid_in_url_query"`

	SessionProvider string `mapstructure:"session_provider" json:"session_provider" yaml:"session_provider" toml:"session_provider"`

	SessionName string `mapstructure:"session_name" json:"session_name" yaml:"session_name" toml:"session_name"`

	SessionGCMaxLifetime int64 `mapstructure:"session_gc_max_lifetime" json:"session_gc_max_lifetime" yaml:"session_gc_max_lifetime" toml:"session_gc_max_lifetime"`

	SessionProviderConfig string `mapstructure:"session_provider_config" json:"session_provider_config" yaml:"session_provider_config" toml:"session_provider_config"`

	SessionCookieLifeTime int `mapstructure:"session_cookie_life_time" json:"session_cookie_life_time" yaml:"session_cookie_life_time" toml:"session_cookie_life_time"`

	SessionDomain string `mapstructure:"session_domain" json:"session_domain" yaml:"session_domain" toml:"session_domain"`

	SessionNameInHTTPHeader string `mapstructure:"session_name_in_http_header" json:"session_name_in_http_header" yaml:"session_name_in_http_header" toml:"session_name_in_http_header"`

	SessionCookieSameSite http.SameSite `mapstructure:"session_cookie_same_site" json:"session_cookie_same_site" yaml:"session_cookie_same_site" toml:"session_cookie_same_site"`

	SessionIDPrefix string `mapstructure:"session_id_prefix" json:"session_id_prefix" yaml:"session_id_prefix" toml:"session_id_prefix"`
}

// LogConfig holds logging configuration.
type LogConfig struct {
	AccessLogs bool `mapstructure:"access_logs" json:"access_logs" yaml:"access_logs" toml:"access_logs"`

	EnableStaticLogs bool `mapstructure:"enable_static_logs" json:"enable_static_logs" yaml:"enable_static_logs" toml:"enable_static_logs"`

	FileLineNum bool `mapstructure:"file_line_num" json:"file_line_num" yaml:"file_line_num" toml:"file_line_num"`

	AccessLogsFormat string `mapstructure:"access_logs_format" json:"access_logs_format" yaml:"access_logs_format" toml:"access_logs_format"`

	Outputs map[string]string `mapstructure:"outputs" json:"outputs" yaml:"outputs" toml:"outputs"`
}
