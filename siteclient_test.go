package omadaclient

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/kwitsch/omadaclient/model"
)

const (
	testUser     = "api"
	testPassword = `p"a\ss` // breaks a request body that is not encoded
	testToken    = "token"
	testSite     = "Home"
	testSiteID   = "site1"
)

// controller is a fake Omada controller. It has a self-signed certificate, as a real one usually has.
type controller struct {
	*httptest.Server

	clients  []map[string]any
	networks []map[string]any
	devices  []map[string]any
	details  map[string]any // answers of the device and client details by path
	extra    int            // rows that totalRows promises but no page has

	loggedIn bool
	logins   int
}

func newController(t *testing.T) *controller {
	t.Helper()

	c := &controller{details: map[string]any{}}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"omadacId": "cid", "controllerVer": "5.9.31", "apiVer": "3"})
	})
	mux.HandleFunc("POST /cid/api/v2/login", func(w http.ResponseWriter, r *http.Request) {
		var login struct{ Username, Password string }
		if err := json.NewDecoder(r.Body).Decode(&login); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)

			return
		}

		if login.Username != testUser || login.Password != testPassword {
			fmt.Fprint(w, `{"errorCode":-30109,"msg":"Invalid username or password."}`)

			return
		}

		c.loggedIn = true
		c.logins++

		http.SetCookie(w, &http.Cookie{Name: "SESSION", Value: "cookie", Path: "/"})
		answer(w, map[string]any{"token": testToken})
	})
	mux.HandleFunc("GET /cid/api/v2/loginStatus", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"login": c.loggedIn})
	})
	mux.HandleFunc("POST /cid/api/v2/logout", c.session(func(w http.ResponseWriter, _ *http.Request) {
		c.loggedIn = false

		answer(w, nil)
	}))
	mux.HandleFunc("GET /cid/api/v2/users/current", c.session(func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"name": testUser, "privilege": map[string]any{"sites": []any{
			map[string]any{"key": "site0", "name": "Office"},
			map[string]any{"key": testSiteID, "name": testSite},
		}}})
	}))

	sitePath := "GET /cid/api/v2/sites/" + testSiteID
	mux.HandleFunc(sitePath+"/devices", c.session(func(w http.ResponseWriter, _ *http.Request) { answer(w, c.devices) }))
	mux.HandleFunc(sitePath+"/clients", c.session(func(w http.ResponseWriter, r *http.Request) { c.page(w, r, c.clients) }))
	mux.HandleFunc(sitePath+"/setting/lan/networks", c.session(func(w http.ResponseWriter, r *http.Request) {
		c.page(w, r, c.networks)
	}))
	mux.HandleFunc(sitePath+"/{kind}/{mac}", c.session(func(w http.ResponseWriter, r *http.Request) {
		detail, ok := c.details[r.PathValue("kind")+"/"+r.PathValue("mac")]
		if !ok {
			fmt.Fprint(w, `{"errorCode":-1,"msg":"General error."}`)

			return
		}

		answer(w, detail)
	}))

	c.Server = httptest.NewTLSServer(mux)
	t.Cleanup(c.Close)

	return c
}

func answer(w http.ResponseWriter, result any) {
	_ = json.NewEncoder(w).Encode(map[string]any{"errorCode": 0, "msg": "Success.", "result": result})
}

// session rejects requests without the token and the cookie of the login.
func (c *controller) session(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("SESSION")
		if !c.loggedIn || r.Header.Get("Csrf-Token") != testToken || err != nil || cookie.Value != "cookie" {
			fmt.Fprint(w, `{"errorCode":-1200,"msg":"Your session has expired."}`)

			return
		}

		next(w, r)
	}
}

func (c *controller) page(w http.ResponseWriter, r *http.Request, rows []map[string]any) {
	number, _ := strconv.Atoi(r.FormValue("currentPage"))
	size, _ := strconv.Atoi(r.FormValue("currentPageSize"))

	if number > 100 {
		http.Error(w, "endless paging", http.StatusTooManyRequests)

		return
	}

	from := min((number-1)*size, len(rows))
	to := min(from+size, len(rows))
	answer(w, map[string]any{"totalRows": len(rows) + c.extra, "currentPage": number, "data": rows[from:to]})
}

func newClient(t *testing.T, c *controller) *SiteClient {
	t.Helper()

	client, err := NewSiteClient(c.URL, testSite, testUser, testPassword, true, false)
	if err != nil {
		t.Fatal(err)
	}

	return client
}

func TestNewSiteClientLogsOut(t *testing.T) {
	c := newController(t)
	client := newClient(t, c)

	if c.logins != 1 || c.loggedIn {
		t.Errorf("%d logins, session open: %t", c.logins, c.loggedIn)
	}

	if client.siteId != testSiteID {
		t.Errorf("site ID %q", client.siteId)
	}
}

func TestDefaultSiteNeedsNoLogin(t *testing.T) {
	c := newController(t)

	client, err := NewSiteClient(c.URL, "", testUser, testPassword, true, false)
	if err != nil {
		t.Fatal(err)
	}

	if client.siteId != "Default" || c.logins != 0 {
		t.Errorf("site ID %q, %d logins", client.siteId, c.logins)
	}
}

func TestUnknownSiteLeavesNoSession(t *testing.T) {
	c := newController(t)

	_, err := NewSiteClient(c.URL, "Elsewhere", testUser, testPassword, true, false)
	if err == nil || !strings.Contains(err.Error(), "Elsewhere") {
		t.Errorf("error %v", err)
	}

	if c.logins != 1 || c.loggedIn {
		t.Errorf("%d logins, session open: %t", c.logins, c.loggedIn)
	}
}

func TestWrongPassword(t *testing.T) {
	c := newController(t)

	_, err := NewSiteClient(c.URL, testSite, testUser, "wrong", true, false)
	if err == nil || !strings.Contains(err.Error(), "Invalid username or password.") {
		t.Errorf("error %v", err)
	}
}

func TestCertificateIsVerifiedByDefault(t *testing.T) {
	c := newController(t)

	if _, err := NewSiteClient(c.URL, testSite, testUser, testPassword, false, false); err == nil {
		t.Error("a self-signed certificate was accepted without skipVerify")
	}
}

func TestMissingControllerID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { answer(w, nil) }))
	defer server.Close()

	if _, err := NewSiteClient(server.URL, "", testUser, testPassword, false, false); err == nil {
		t.Error("no error")
	}
}

func TestSessionIsReusedAndRenewed(t *testing.T) {
	c := newController(t)
	client := newClient(t, c)

	for range 2 {
		if _, err := client.GetUserInfo(); err != nil {
			t.Fatal(err)
		}
	}

	if c.logins != 2 { // one by NewSiteClient, one here
		t.Errorf("%d logins", c.logins)
	}

	c.loggedIn = false // expired

	if _, err := client.GetUserInfo(); err != nil {
		t.Fatal(err)
	}

	if c.logins != 3 {
		t.Errorf("%d logins after the session expired", c.logins)
	}

	client.Close()

	if c.loggedIn || client.HasActiveSession() {
		t.Error("Close left the session open")
	}
}

func TestGetDevices(t *testing.T) {
	c := newController(t)
	c.devices = []map[string]any{
		{"type": "gateway", "mac": "AA", "name": "router", "site": testSiteID},
		{"type": "switch", "mac": "BB", "name": "switch", "site": testSiteID},
		{"type": "ap", "mac": "CC", "name": "ap", "site": testSiteID},
		{"type": "ap", "mac": "DD", "name": "other", "site": "site0"},
	}
	c.details = map[string]any{
		"gateways/AA": map[string]any{"lanClientStats": []any{map[string]any{"lanName": "LAN", "ip": "192.0.2.1"}}},
		"switches/BB": map[string]any{"portNum": 8},
		"eaps/CC":     map[string]any{"echoServer": "192.0.2.9"},
	}
	client := newClient(t, c)

	devices, err := client.GetDevices(false)
	if err != nil {
		t.Fatal(err)
	}

	if len(*devices) != 3 || (*devices)[0].Name != "router" || (*devices)[0].LanClientStats != nil {
		t.Errorf("devices %+v", *devices)
	}

	devices, err = client.GetDevices(true)
	if err != nil {
		t.Fatal(err)
	}

	d := *devices
	if len(d) != 3 {
		t.Fatalf("%d devices", len(d))
	}

	if len(d[0].LanClientStats) != 1 || d[0].LanClientStats[0].IP != "192.0.2.1" {
		t.Errorf("gateway without details: %+v", d[0])
	}

	if d[1].PortNum != 8 || d[2].EchoServer != "192.0.2.9" || d[2].Name != "ap" {
		t.Errorf("devices without details: %+v", d[1:])
	}
}

func TestUnknownDeviceType(t *testing.T) {
	client := newClient(t, newController(t))

	if err := client.GetDeviceDetails(&model.Device{Type: "olt", Mac: "AA"}); err == nil {
		t.Error("no error")
	}
}

func rows(count int) []map[string]any {
	result := make([]map[string]any, count)
	for i := range result {
		result[i] = map[string]any{"mac": strconv.Itoa(i), "name": "n" + strconv.Itoa(i), "site": testSiteID}
	}

	return result
}

func TestGetClients(t *testing.T) {
	for _, count := range []int{0, 1, 10, 25} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			c := newController(t)
			c.clients = rows(count)

			for i := range count {
				c.details["clients/"+strconv.Itoa(i)] = map[string]any{"hostName": "h" + strconv.Itoa(i)}
			}

			client := newClient(t, c)

			for _, detailed := range []bool{false, true} {
				clients, err := client.GetClients(detailed)
				if err != nil {
					t.Fatal(err)
				}

				if len(*clients) != count {
					t.Fatalf("%d clients", len(*clients))
				}

				for i, cl := range *clients {
					host := ""
					if detailed {
						host = "h" + strconv.Itoa(i)
					}

					if cl.Name != "n"+strconv.Itoa(i) || cl.HostName != host {
						t.Errorf("detailed %t, client %d: %q %q", detailed, i, cl.Name, cl.HostName)
					}
				}
			}
		})
	}
}

func TestGetNetworks(t *testing.T) {
	c := newController(t)
	c.networks = append(rows(12), map[string]any{"name": "other", "site": "site0"})

	networks, err := newClient(t, c).GetNetworks()
	if err != nil {
		t.Fatal(err)
	}

	if len(*networks) != 12 || (*networks)[11].Name != "n11" {
		t.Errorf("networks %+v", *networks)
	}
}

// A client that disconnects between two pages leaves fewer rows than the first page promised.
func TestPagingEndsWhenRowsAreMissing(t *testing.T) {
	c := newController(t)
	c.clients, c.networks, c.extra = rows(12), rows(12), 1
	client := newClient(t, c)

	clients, err := client.GetClients(false)
	if err != nil {
		t.Fatal(err)
	}

	networks, err := client.GetNetworks()
	if err != nil {
		t.Fatal(err)
	}

	if len(*clients) != 12 || len(*networks) != 12 {
		t.Errorf("%d clients, %d networks", len(*clients), len(*networks))
	}
}

func TestErrorsReachTheCaller(t *testing.T) {
	c := newController(t)
	c.devices = []map[string]any{{"type": "ap", "mac": "AA", "site": testSiteID}}
	c.clients = rows(1)
	client := newClient(t, c)

	if _, err := client.GetDevices(true); err == nil {
		t.Error("no error for missing device details")
	}

	if _, err := client.GetClients(true); err == nil {
		t.Error("no error for missing client details")
	}

	c.Close()

	if _, err := client.GetNetworks(); err == nil {
		t.Error("no error for a controller that is down")
	}
}
