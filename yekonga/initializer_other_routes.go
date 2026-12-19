package yekonga

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/robertkonga/yekonga-server-go/v3/config"
	"github.com/robertkonga/yekonga-server-go/v3/datatype"
	"github.com/robertkonga/yekonga-server-go/v3/helper"
	"github.com/robertkonga/yekonga-server-go/v3/helper/console"
)

type WebConfig struct {
	Config                map[string]any   `json:"config"`
	ProfileConfig         map[string]any   `json:"profileConfig"`
	SystemLanguages       []map[string]any `json:"systemLanguages"`
	SystemDefaultLanguage []map[string]any `json:"systemDefaultLanguage"`
	SystemPermissions     []map[string]any `json:"systemPermissions"`
	SystemTemplateConfig  map[string]any   `json:"systemTemplateConfig"`
}

func (y *YekongaData) GetWebConfig(req *Request) WebConfig {
	locale := "en"
	tenantConfig := y.GetTenantConfig(req)

	// console.Log("Tenant config for", tenantConfig)
	// auth := *req.Auth()
	client := *req.Client()
	config := map[string]any{}
	profileConfig := map[string]any{}
	systemTemplateConfig := map[string]any{}
	systemPermissions := []map[string]any{}
	port := client.Port

	if helper.IsEmpty(port) || port == "80" || port == "443" {
		port = ""
	} else {
		port = ":" + port
	}

	baseUrl := client.Proto + "://" + client.Host + port
	systemLanguages := []map[string]interface{}{}
	systemDefaultLanguage := []map[string]interface{}{}

	listA := make([]datatype.DataMap, 0)

	if y.Config.IsAuthorizationServer {
		listA = *(y.ModelQuery("TranslatorLanguage").Find(nil))
	}

	countA := len(listA)

	for i := 0; i < countA; i++ {
		e := (listA)[i]
		d := datatype.DataMap{
			"locale": e["locale"],
			"name":   e["name"],
			"flag":   e["flag"],
			"id":     e["id"],
		}

		systemLanguages = append(systemLanguages, d)
	}

	listB := make([]datatype.DataMap, 0)
	if y.Config.IsAuthorizationServer {
		listB = *(y.ModelQuery("TranslatorTranslation").SkipBeforeCommit().Find(map[string]any{"locale": locale}))
	}
	countB := len(listB)

	for i := 0; i < countB; i++ {
		e := (listB)[i]
		d := datatype.DataMap{
			"id":           e["id"],
			"locale":       e["locale"],
			"name":         e["name"],
			"namespace":    e["namespace"],
			"group":        e["group"],
			"item":         e["item"],
			"descriptions": e["descriptions"],
			"text":         e["text"],
			"locked":       e["locked"],
		}

		systemDefaultLanguage = append(systemDefaultLanguage, d)
	}

	logoUrl := helper.GetValueOf(tenantConfig, "logoUrl")
	faviconUrl := helper.GetValueOf(tenantConfig, "faviconUrl")
	tenantId := helper.GetValueOf(tenantConfig, "tenantId")
	tenantName := helper.GetValueOf(tenantConfig, "tenantName")
	description := helper.GetValueOf(tenantConfig, "description")

	config["baseUrl"] = baseUrl + y.AppendBaseUrl("/")
	config["logoUrl"] = logoUrl
	config["faviconUrl"] = faviconUrl
	config["primaryColor"] = y.primaryColor(tenantConfig)
	config["host"] = client.Host
	config["appName"] = y.Config.AppName
	config["description"] = description
	config["tenantId"] = tenantId
	config["tenantName"] = tenantName

	if tenantConfig != nil && tenantConfig.ProfileId != "" {
		config["profileId"] = tenantConfig.ProfileId
		config["profileName"] = tenantConfig.ProfileName
	}
	config["endToEndEncryption"] = y.Config.EndToEndEncryption
	if encryption := y.encryptionWebConfig(); encryption != nil {
		config["endToEndEncryptionMode"] = encryption["mode"]
		config["encryptionRoutes"] = encryption["routes"]
		if publicKey, ok := encryption["publicKey"]; ok {
			config["encryptionPublicKey"] = publicKey
		}
	}
	config["apiRoute"] = y.AppendBaseUrl(y.Config.Graphql.ApiRoute)
	config["authRoute"] = y.AppendBaseUrl(y.Config.Graphql.ApiAuthRoute)
	config["googleApiKey"] = y.Config.GoogleApiKey
	config["googleClientId"] = y.Config.GoogleClientId
	config["googleClientSecret"] = y.Config.GoogleClientSecret
	config["cryptojsKey"] = y.Config.Authentication.CryptoJsKey
	config["cryptojsIv"] = y.Config.Authentication.CryptoJsIv
	config["userIdentifiers"] = y.Config.UserIdentifiers
	config["locale"] = locale
	config["language"] = locale

	return WebConfig{
		Config:                config,
		ProfileConfig:         profileConfig,
		SystemLanguages:       systemLanguages,
		SystemDefaultLanguage: systemDefaultLanguage,
		SystemPermissions:     systemPermissions,
		SystemTemplateConfig:  systemTemplateConfig,
	}
}

// primaryColor is the primary colour of the web config: the tenant's (its
// light theme's semantic primary), else the server's branding, else the
// default theme's.
func (y *YekongaData) primaryColor(tenantConfig *config.TenantConfig) string {
	if tenantConfig != nil && tenantConfig.PrimaryColor != "" {
		return tenantConfig.PrimaryColor
	}

	if y.Config != nil && y.Config.Branding.PrimaryColor != "" {
		return y.Config.Branding.PrimaryColor
	}

	return string(config.DefaultTheme().LightTheme.Semantic.Primary)
}

// tenantConfigPrivateKeys are TenantConfig fields never sent to clients:
// the tenant's SMTP/SMS/WhatsApp gateway settings, which include credentials.
var tenantConfigPrivateKeys = []string{"smtp", "sms", "whatsapp"}

func (y *YekongaData) initializerOtherRoutes() {

	y.All("/upload", func(req *Request, res *Response) {
		y.uploadFileHandler(*res.httpResponseWriter, req)
	})

	y.All("/upload-files", func(req *Request, res *Response) {
		y.uploadMultipleFileHandler(*res.httpResponseWriter, req)
	})

	y.All("/excel-to-csv", func(req *Request, res *Response) {
		uploadExcelFileHandler(*res.httpResponseWriter, req.HttpRequest)
	})

	y.All("/languages", func(req *Request, res *Response) {
		languages := []map[string]interface{}{}

		list := y.ModelQuery("TranslatorLanguage").SkipBeforeCommit().Find(nil)
		count := len(*list)

		for i := 0; i < count; i++ {
			e := (*list)[i]
			d := datatype.DataMap{
				"locale": e["locale"],
				"name":   e["name"],
				"flag":   e["flag"],
				"id":     e["locale"],
			}

			languages = append(languages, d)
		}

		res.Json(languages)
	})

	y.All("/translations/:locale", func(req *Request, res *Response) {
		locale := req.Param("locale")
		translations := []map[string]interface{}{}
		list := y.ModelQuery("TranslatorTranslation").SkipBeforeCommit().Find(map[string]any{"locale": locale})
		count := len(*list)

		for i := 0; i < count; i++ {
			e := (*list)[i]
			d := datatype.DataMap{
				"id":           e["id"],
				"locale":       e["locale"],
				"name":         e["name"],
				"namespace":    e["namespace"],
				"group":        e["group"],
				"item":         e["item"],
				"descriptions": e["descriptions"],
				"text":         e["text"],
				"locked":       e["locked"],
			}

			translations = append(translations, d)
		}

		res.Json(translations)
	})

	y.All("/config/data", func(req *Request, res *Response) {
		wetConfig := y.GetWebConfig(req)

		res.Json(map[string]interface{}{
			"config":                wetConfig.Config,
			"profileConfig":         wetConfig.ProfileConfig,
			"systemLanguages":       wetConfig.SystemLanguages,
			"systemDefaultLanguage": wetConfig.SystemDefaultLanguage,
			"systemPermissions":     wetConfig.SystemPermissions,
			"systemTemplateConfig":  wetConfig.SystemTemplateConfig,
		})
	})

	y.All("/config/report", func(req *Request, res *Response) {
		config := map[string]any{"reportConfig": nil}

		res.Json(config)
	})

	y.All("/permissions", func(req *Request, res *Response) {
		config := map[string]any{}

		auth := req.Auth()
		if auth == nil {
			config["error"] = "You must login first"
		} else {
			config["permissions"] = []interface{}{}
		}

		res.Json(config)
	})

	y.All("/config", func(req *Request, res *Response) {
		wetConfig := y.GetWebConfig(req)

		content := "window['systemLanguages'] = " + helper.ToJson(wetConfig.SystemLanguages) + ";\n" +
			"window['systemDefaultLanguage'] = " + helper.ToJson(wetConfig.SystemDefaultLanguage) + ";\n" +
			"window['systemTemplateConfig'] = {};\n" +
			"window['systemPermissions'] = " + helper.ToJson(wetConfig.SystemPermissions) + ";\n" +
			"window['systemConfig'] = " + helper.ToJson(wetConfig.Config) + ";\n" +
			"window['YekongaSystemConfig'] = " + helper.ToJson(wetConfig.Config) + ";\n" +
			"window['ProfileConfig'] = " + helper.ToJson(wetConfig.ProfileConfig) + ";\n"

		res.SetHeader("Cache-Control", "public, max-age=0")
		res.SetHeader("content-type", "application/javascript; charset=UTF-8")
		res.Byte([]byte(content))
	})

	y.Get("/tenant-by-profile/:profileId", func(req *Request, res *Response) {
		profileId := req.Param("profileId")

		res.Json(datatype.DataMap{
			"tenantId": y.GetTenantByProfileId(profileId),
		})
	})

	y.Get("/tenant", func(req *Request, res *Response) {
		client := req.Client()
		host := client.OriginDomain()

		var domain any
		var tenantId any
		var tenantName any
		var profile *datatype.DataMap

		if req.App.Config.HasTenant {
			records := y.resolveHost(host)
			tenant := records.tenant
			profile = records.profile

			if helper.IsNotEmpty(tenant) {
				domain = host
				tenantId = helper.GetValueOfString(tenant, "_id")
				tenantName = helper.GetValueOfString(tenant, "name")
			}
		}

		if helper.IsNotEmpty(tenantId) {
			data := datatype.DataMap{
				"domain":   domain,
				"tenantId": tenantId,
				"name":     tenantName,
			}

			// The host is one of the tenant's profiles'.
			if profile != nil {
				data["profileId"] = syncRecordId(*profile)
				data["profileName"] = helper.GetValueOfString(profile, "name")
			}

			res.Json(data)
			return
		}

		res.Status(404)
		res.Json(datatype.DataMap{
			"error": "Tenant not found",
		})
	})

	y.Get("/tenant-config", func(req *Request, res *Response) {
		tenantConfig := y.GetTenantConfig(req)
		// console.Error("tenantConfig", tenantConfig)

		if helper.IsNotEmpty(tenantConfig) {
			data := helper.ToMap[interface{}](tenantConfig)

			// This route is public; the gateway settings hold credentials.
			for _, key := range tenantConfigPrivateKeys {
				delete(data, key)
			}

			res.Json(data)
			return
		}

		res.Status(404)
		res.Json(datatype.DataMap{
			"error": "Tenant config not found",
		})
	})

	// Files uploaded with the googleDrive storage driver.
	y.Get("/download/drive/:fileId", y.serveGoogleDriveFile)
	y.Get("/download/drive/:fileId.:ext", y.serveGoogleDriveFile)

	y.All("/download/:filename.:ext", func(req *Request, res *Response) {
		filename := req.Param("filename")
		ext := req.Param("ext")
		title := req.Query("title")
		// console.Log(filename, ext, title)

		publicDir, _ := helper.GetPublicPath()
		file := path.Join(publicDir, "tmp", filename+"."+ext)

		if helper.IsNotEmpty(title) {
			title = title + "." + ext
		}

		res.Download(file, title)
	})

	y.Get("/generate/qrcode.:ext", func(req *Request, res *Response) {
		ext := strings.ToLower(req.Param("ext"))
		data := req.Query("data")

		contentType := map[string]string{
			"png": "image/png",
			"svg": "image/svg+xml",
		}[ext]
		if contentType == "" {
			res.Status(http.StatusBadRequest)
			res.Json(datatype.DataMap{"error": "Unsupported extension, use png or svg"})
			return
		}
		if data == "" {
			res.Status(http.StatusBadRequest)
			res.Json(datatype.DataMap{"error": "Query key 'data' is required"})
			return
		}

		iconPath, cleanup := y.QrIconPath(req)
		defer cleanup()

		// GenerateQRWithIcon picks the format from the output extension.
		file := filepath.Join(os.TempDir(), helper.UUID()+"."+ext)
		defer os.Remove(file)

		_, err := helper.GenerateQRWithIcon(data, iconPath, file)
		if err != nil && iconPath != "" {
			// The favicon may be in a format that can't be decoded (e.g. .ico),
			// so fall back to a plain QR code rather than failing the request.
			console.Warn("qrcode icon", iconPath, err.Error())
			_, err = helper.GenerateQRWithIcon(data, "", file)
		}
		if err != nil {
			res.Status(http.StatusInternalServerError)
			res.Json(datatype.DataMap{"error": err.Error()})
			return
		}

		content, err := os.ReadFile(file)
		if err != nil {
			res.Status(http.StatusInternalServerError)
			res.Json(datatype.DataMap{"error": err.Error()})
			return
		}

		res.SetHeader("content-type", contentType)
		res.Byte(content)
	})

	y.Get("/yekonga/yekonga.js", func(req *Request, res *Response) {
		scripts := ""
		wetConfig := y.GetWebConfig(req)
		client := *req.Client()
		var content []byte

		config := fmt.Sprintf(`window.YekongaServer = {};
			window.YekongaServer.Applications = {};
			window.socket = null;
			window.socketSystem = null;
			window.YekongaServer.host = %s;
			window.YekongaServer.proto = %s;
			window.YekongaServer.port = %s;
			window.YekongaServer.tenantId = %s;
			window.YekongaServer.baseUrl = %s;
			window.YekongaServer.graphql = %s;
			window.YekongaServer.encryption = %s;
			if(typeof window.$authUrl == "undefined") { window.$authUrl = %s; }
			if(typeof window.$authBase == "undefined") { window.$authBase = %s; }`,
			helper.ToJson(client.Host),
			helper.ToJson(client.Proto),
			helper.ToJson(client.Port),
			helper.ToJson(helper.GetValueOfString(wetConfig.Config, "tenantId")),
			helper.ToJson(helper.GetValueOfString(wetConfig.Config, "baseUrl")),
			helper.ToJson(y.AppendBaseUrl(y.Config.Graphql.ApiRoute)),
			helper.ToJson(y.encryptionWebConfig()),
			helper.ToJson(y.AppendBaseUrl("/")),
			helper.ToJson(y.AppendBaseUrl("/")),
		)

		scripts += config + "\n"

		content, _ = StaticFS.ReadFile("static/dk/axios.min.js")
		scripts += string(content) + "\n"

		content, _ = StaticFS.ReadFile("static/sdk/simplepeer.min.js")
		scripts += string(content) + "\n"

		content, _ = StaticFS.ReadFile("static/sdk/yekonga.io.js")
		scripts += string(content) + "\n"

		content, _ = StaticFS.ReadFile("static/sdk/webRTC.js")
		scripts += string(content) + "\n"

		content, _ = StaticFS.ReadFile("static/sdk/yekonga.js")
		scripts += string(content) + "\n"

		res.SetHeader("Cache-Control", "public, max-age=0")
		res.SetHeader("content-type", "application/javascript")
		scripts, _ = helper.Minify(scripts)
		res.Byte([]byte(scripts))
	})

	y.Get("/theme.css", runCustomCSS(y, true))
	y.Get("/custom-style.css", runCustomCSS(y, false))

	if y.Config.ApiPlaygroundEnable || y.Config.AuthPlaygroundEnable {
		y.Get("/playground", func(req *Request, res *Response) {
			content, _ := StaticFS.ReadFile("static/playground/index.html")
			html := string(content)

			apiRoute := y.AppendBaseUrl(y.Config.Graphql.ApiRoute)
			baseUrl := y.AppendBaseUrl("")
			if baseUrl == "/" {
				baseUrl = ""
			}

			data := map[string]interface{}{
				"apiRoute": apiRoute,
				"baseUrl":  baseUrl,
			}
			// console.Log("data", y.Config.BaseUrl, data)
			html = helper.TextTemplate(html, data, nil)

			res.Html(html)
		})

		y.Get("/playground/font.css", func(req *Request, res *Response) {
			content, _ := StaticFS.ReadFile("static/playground/font.css")

			res.SetHeader("content-type", "text/css; charset=utf-8")
			res.Byte(content)
		})

		y.Get("/playground/index.css", func(req *Request, res *Response) {
			content, _ := StaticFS.ReadFile("static/playground/index.css")

			res.SetHeader("content-type", "text/css; charset=utf-8")
			res.Byte(content)
		})

		y.Get("/playground/favicon.png", func(req *Request, res *Response) {
			content, _ := StaticFS.ReadFile("static/playground/fovicon.png")

			res.SetHeader("content-type", "image/png")
			res.Byte(content)
		})

		y.Get("/playground/middleware.js", func(req *Request, res *Response) {
			content, _ := StaticFS.ReadFile("static/playground/middleware.js")

			res.SetHeader("content-type", "text/javascript")
			res.Byte(content)
		})
	}

	y.Get("/placeholder.jpg", func(req *Request, res *Response) {
		content, _ := StaticFS.ReadFile("static/placeholder.jpg")

		res.SetHeader("content-type", "image/jpeg")
		res.Byte(content)
	})
}

// qrIconPath returns a local file for the tenant's favicon (or the branding
// favicon when there is no tenant), and a cleanup func for any temp download.
// It returns "" when there is no usable favicon.
func (y *YekongaData) QrIconPath(req *Request) (string, func()) {
	noop := func() {}

	faviconUrl := y.Config.Branding.FaviconUrl
	if tenantConfig := y.GetTenantConfig(req); tenantConfig != nil && tenantConfig.FaviconUrl != "" {
		// console.Error("faviconUrl", tenantConfig)
		faviconUrl = tenantConfig.FaviconUrl
	}

	if faviconUrl == "" {
		return "", noop
	}

	u, err := url.Parse(faviconUrl)
	if err != nil {
		return "", noop
	}

	// Favicons served by this server live under public/, so prefer the local file.
	urlPath := strings.TrimPrefix(u.Path, strings.TrimSuffix(y.Config.BaseUrl, "/"))
	publicDir := helper.GetPath("public")
	localFile := filepath.Join(publicDir, filepath.FromSlash(path.Clean("/"+urlPath)))
	if info, err := os.Stat(localFile); err == nil && info.Mode().IsRegular() {
		return localFile, noop
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return "", noop
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(faviconUrl)
	if err != nil {
		return "", noop
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", noop
	}

	file, err := os.CreateTemp("", "qr-icon-*"+path.Ext(u.Path))
	if err != nil {
		return "", noop
	}
	cleanup := func() { os.Remove(file.Name()) }

	// Cap the download: a favicon has no business being large.
	_, err = io.Copy(file, io.LimitReader(resp.Body, 5<<20))
	file.Close()
	if err != nil {
		cleanup()
		return "", noop
	}

	return file.Name(), cleanup
}

func (y *YekongaData) initializerSocketRoutes() {

	y.Get("/yekonga.io/yekonga.io.js", func(req *Request, res *Response) {
		scripts := ""
		var content []byte

		content, _ = StaticFS.ReadFile("static/sdk/yekonga.io.js")
		scripts += string(content) + "\n"

		res.SetHeader("Cache-Control", "public, max-age=0")
		res.SetHeader("content-type", "application/javascript")
		res.Byte([]byte(scripts))
	})

	y.All("/yekonga.io/", func(req *Request, res *Response) {
		(*res.httpResponseWriter).Header().Set("access-control-allow-origin", "*")
		(*res.httpResponseWriter).Header().Set("access-control-allow-headers", "content-type, authorization, x-requested-with, x-csrf-token, timezone, upgrade-insecure-requests")

		console.Error("/yekonga.io/", req.Body())
		y.socketServer.ServeWS(req, res)
	})
}

// runCustomCSS serves the SetCustomCSS output. With themeFallback, a missing
// or empty custom CSS is replaced by the tenant's (or default) theme variables.
func runCustomCSS(y *YekongaData, themeFallback bool) Handler {
	return func(req *Request, res *Response) {
		content := "/* @charset \"UTF-8\"; */\n"
		css := ""

		custom, err := y.CustomCSS(req, res)
		if err == nil && helper.IsNotEmpty(custom) {
			if str, ok := custom.(string); ok {
				css = str
			}
		}

		if themeFallback && strings.TrimSpace(css) == "" {
			css = ThemeCSS(y.requestTheme(req), req.Client().OriginDomain())
		}
		content += css

		res.SetHeader("Cache-Control", "public, max-age=0")
		res.SetHeader("content-type", "text/css; charset=utf-8")
		res.Byte([]byte(content))
	}
}

func uploadExcelFileHandler(w http.ResponseWriter, r *http.Request) {
	contentType := r.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "multipart/form-data") {
		http.Error(w, "Expected multipart/form-data", http.StatusUnsupportedMediaType)
		return
	}

	// to account for form headers and boundaries.
	maxUploadSize := int64(310 << 20) // ~310 MB
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)

	// 1. Parse the multipart form (max 32MB in memory)
	err := r.ParseMultipartForm(32 << 20)

	if err != nil {
		console.Error(err.Error())
		http.Error(w, "Form too large", http.StatusBadRequest)
		return
	}

	// 2. Retrieve the file from form data
	file, handler, err := r.FormFile("file")

	if err != nil {
		console.Error(err.Error())
		http.Error(w, "Error retrieving the file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	// 3. Create the destination directory if it doesn't exist
	uploadDir := filepath.Join(helper.GetPath("public"), "uploads")
	os.MkdirAll(uploadDir, os.ModePerm)

	fileExt := filepath.Ext(handler.Filename)
	// 4. Create a local file to save the uploaded data
	savedFile := filepath.Join(uploadDir, helper.GetHexString(24)+fileExt)
	dst, err := os.Create(savedFile)
	if err != nil {
		http.Error(w, "Error saving the file", http.StatusInternalServerError)
		return
	}
	defer dst.Close()

	// 5. Copy the uploaded file to the destination
	if _, err := io.Copy(dst, file); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	fileDataPath, _ := helper.ConvertExcelToCSV(savedFile)
	fileData := helper.ReadFile(fileDataPath)

	defer helper.RemoveFile(fileDataPath)
	defer helper.RemoveFile(savedFile)

	// 1. Set the header so the client (Vue/Postman) knows it's JSON
	w.Header().Set("Content-Type", "application/json")

	// 2. Prepare your data
	data := map[string]interface{}{
		"status": "success",
		"csv":    fileData,
	}

	// 3. Encode directly to the response writer
	if err := json.NewEncoder(w).Encode(data); err != nil {
		// If encoding fails, we can't change the header anymore,
		// but we can log the error.
		fmt.Println("Error encoding JSON:", err)
		fmt.Fprint(w, err.Error())
	}
}

// parseUploadForm checks the request is multipart and parses it, writing the
// error response itself when it fails.
func parseUploadForm(w http.ResponseWriter, r *http.Request) bool {
	contentType := r.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "multipart/form-data") {
		http.Error(w, "Expected multipart/form-data", http.StatusUnsupportedMediaType)
		return false
	}

	// to account for form headers and boundaries.
	maxUploadSize := int64(310 << 20) // ~310 MB
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)

	// Parse the multipart form (max 32MB in memory)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		console.Error(err.Error())
		http.Error(w, "Form too large", http.StatusBadRequest)
		return false
	}

	return true
}

func writeUploadedFiles(w http.ResponseWriter, fileNames []string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	data := map[string]interface{}{
		"status": "success",
		"files":  fileNames,
	}

	if err := json.NewEncoder(w).Encode(data); err != nil {
		console.Error("Error encoding JSON:", err.Error())
	}
}

// uploadTenantId is the tenant an upload belongs to ("" for none).
func uploadTenantId(req *Request) string {
	if tenantId := req.TenantId(); helper.IsNotEmpty(tenantId) {
		return helper.ToString(tenantId)
	}
	return ""
}

// uploadFileHandler stores the single file sent as "file" with the
// configured storage driver (config.storage) and returns its URL.
func (y *YekongaData) uploadFileHandler(w http.ResponseWriter, req *Request) {
	r := req.HttpRequest
	if !parseUploadForm(w, r) {
		return
	}

	_, fileHeader, err := r.FormFile("file")
	if err != nil {
		console.Error(err.Error())
		http.Error(w, "Error retrieving the file", http.StatusBadRequest)
		return
	}

	uploadedUrl, err := y.saveUploadedFile(fileHeader, r.Host, uploadTenantId(req))
	if err != nil {
		console.Error("upload:", err.Error())
		http.Error(w, "Error saving the file", http.StatusInternalServerError)
		return
	}

	writeUploadedFiles(w, []string{uploadedUrl})
}

// uploadMultipleFileHandler stores every file sent as "files" with the
// configured storage driver (config.storage) and returns their URLs.
func (y *YekongaData) uploadMultipleFileHandler(w http.ResponseWriter, req *Request) {
	r := req.HttpRequest
	if !parseUploadForm(w, r) {
		return
	}

	files := r.MultipartForm.File["files"]
	fileNames := make([]string, 0, len(files))

	for _, fileHeader := range files {
		uploadedUrl, err := y.saveUploadedFile(fileHeader, r.Host, uploadTenantId(req))
		if err != nil {
			console.Error("upload:", fileHeader.Filename, err.Error())
			http.Error(w, "Unable to save file", http.StatusInternalServerError)
			return
		}
		fileNames = append(fileNames, uploadedUrl)
	}

	writeUploadedFiles(w, fileNames)
}
