package omadaclient

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kwitsch/omadaclient/model"
)

const (
	testAPIKey = "AK-key"
	testSecret = "secret"
)

// openController is a fake controller with the Open API.
type openController struct {
	*httptest.Server

	sites     []map[string]any
	rows      map[string][]map[string]any // lists by name
	details   map[string]any              // answers of the details by path
	extra     int                         // rows that totalRows promises but no page has
	expiresIn int

	token  string // the valid access token
	logins int
}

func newOpenController(t *testing.T) *openController {
	t.Helper()

	c := &openController{
		sites: []map[string]any{
			{"siteId": "site0", "name": "Office", "primary": true},
			{"siteId": testSiteID, "name": testSite},
		},
		rows:      map[string][]map[string]any{},
		details:   map[string]any{},
		expiresIn: 7200,
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"omadacId": "cid", "controllerVer": "6.5.0", "apiVer": 3})
	})
	mux.HandleFunc("POST /openapi/authorize/token", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)

		if r.URL.Query().Get("grant_type") != "client_credentials" || body["omadacId"] != "cid" ||
			body["client_id"] != "id" || body["client_secret"] != testSecret {
			fmt.Fprint(w, `{"errorCode":-44106,"msg":"The client id or client secret is invalid"}`)

			return
		}

		c.logins++
		c.token = "AT-" + strconv.Itoa(c.logins)
		answer(w, map[string]any{"accessToken": c.token, "tokenType": "bearer", "expiresIn": c.expiresIn})
	})
	mux.HandleFunc("GET /openapi/v1/cid/sites", c.auth(func(w http.ResponseWriter, r *http.Request) {
		c.page(w, r, c.sites)
	}))

	sitePath := "GET /openapi/v1/cid/sites/" + testSiteID
	mux.HandleFunc(sitePath+"/{list}", c.auth(func(w http.ResponseWriter, r *http.Request) {
		// Only this list has a second version, and it is rejected without the header.
		if version := r.Header.Get("Api-Version"); (r.PathValue("list") == "lan-networks") != (version == "v2") {
			http.NotFound(w, r)

			return
		}

		c.page(w, r, c.rows[r.PathValue("list")])
	}))
	mux.HandleFunc(sitePath+"/{path...}", c.auth(func(w http.ResponseWriter, r *http.Request) {
		detail, ok := c.details[r.PathValue("path")]
		if !ok {
			fmt.Fprint(w, `{"errorCode":-39050,"msg":"This device does not exist."}`)

			return
		}

		if code, ok := detail.(int); ok {
			fmt.Fprintf(w, `{"errorCode":%d,"msg":"Failed."}`, code)

			return
		}

		answer(w, detail)
	}))

	c.Server = httptest.NewTLSServer(mux)
	t.Cleanup(c.Close)

	return c
}

func (c *openController) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch auth := r.Header.Get("Authorization"); {
		case auth == "Bearer "+testAPIKey, c.token != "" && auth == "AccessToken="+c.token:
			next(w, r)
		case strings.HasPrefix(auth, "Bearer "):
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"errorCode":-44211,"msg":"The API Key is Invalid."}`)
		default:
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"errorCode":-44112,"msg":"The access token has expired."}`)
		}
	}
}

func (c *openController) page(w http.ResponseWriter, r *http.Request, rows []map[string]any) {
	number, _ := strconv.Atoi(r.FormValue("page"))
	size, _ := strconv.Atoi(r.FormValue("pageSize"))

	if number < 1 || number > 100 || size < 1 || size > 100 {
		http.Error(w, "invalid page", http.StatusBadRequest)

		return
	}

	from := min((number-1)*size, len(rows))
	to := min(from+size, len(rows))
	answer(w, map[string]any{"totalRows": len(rows) + c.extra, "currentPage": number, "data": rows[from:to]})
}

func newOpenClient(t *testing.T, c *openController, credentials OpenAPICredentials) *OpenAPIClient {
	t.Helper()

	client, err := NewOpenAPIClient(c.URL, testSite, credentials, true, false)
	if err != nil {
		t.Fatal(err)
	}

	return client
}

func TestOpenAPICredentials(t *testing.T) {
	for _, test := range []struct {
		name, err   string
		credentials OpenAPICredentials
		logins      int
	}{
		{name: "API key", credentials: OpenAPICredentials{APIKey: testAPIKey}},
		{name: "client", credentials: OpenAPICredentials{ClientID: "id", ClientSecret: testSecret}, logins: 1},
		{name: "wrong API key", credentials: OpenAPICredentials{APIKey: "AK-x"}, err: "-44211"},
		{name: "wrong secret", credentials: OpenAPICredentials{ClientID: "id", ClientSecret: "x"}, err: "-44106"},
		{name: "none", err: "API key"},
		{name: "no secret", credentials: OpenAPICredentials{ClientID: "id"}, err: "API key"},
		{name: "both", credentials: OpenAPICredentials{APIKey: testAPIKey, ClientID: "id", ClientSecret: testSecret}, err: "API key"},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := newOpenController(t)

			client, err := NewOpenAPIClient(c.URL, testSite, test.credentials, true, false)
			if test.err != "" {
				if err == nil || !strings.Contains(err.Error(), test.err) {
					t.Errorf("error %v", err)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if client.siteId != testSiteID || c.logins != test.logins {
				t.Errorf("site ID %q, %d logins", client.siteId, c.logins)
			}
		})
	}
}

func TestOpenAPISite(t *testing.T) {
	office := map[string]any{"siteId": "a", "name": "Office"}
	home := map[string]any{"siteId": "b", "name": "Home"}
	primary := map[string]any{"siteId": "c", "name": "Main", "primary": true}
	many := make([]map[string]any, 150)

	for i := range many {
		many[i] = map[string]any{"siteId": strconv.Itoa(i), "name": "s" + strconv.Itoa(i)}
	}

	for _, test := range []struct {
		name, site, want string
		sites            []map[string]any
	}{
		{name: "by name", site: "Home", want: "b", sites: []map[string]any{office, home, primary}},
		{name: "second page", site: "s149", want: "149", sites: many},
		{name: "unknown", site: "Elsewhere", sites: []map[string]any{office, home, primary}},
		{name: "primary", want: "c", sites: []map[string]any{office, home, primary}},
		{name: "only site", want: "a", sites: []map[string]any{office}},
		{name: "ambiguous", sites: []map[string]any{office, home}},
		{name: "no site"},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := newOpenController(t)
			c.sites = test.sites

			client, err := NewOpenAPIClient(c.URL, test.site, OpenAPICredentials{APIKey: testAPIKey}, true, false)
			if test.want == "" {
				if err == nil {
					t.Error("no error")
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if client.siteId != test.want {
				t.Errorf("site ID %q", client.siteId)
			}
		})
	}
}

func TestOpenAPITokenIsReusedAndRenewed(t *testing.T) {
	c := newOpenController(t)
	client := newOpenClient(t, c, OpenAPICredentials{ClientID: "id", ClientSecret: testSecret})

	get := func(logins int) {
		t.Helper()

		if _, err := client.GetClients(false); err != nil {
			t.Fatal(err)
		}

		if c.logins != logins {
			t.Errorf("%d logins, want %d", c.logins, logins)
		}
	}

	get(1)

	c.token = "revoked" // the controller rejects the token before it expires

	get(2)

	c.expiresIn = 1 // shorter than the margin: every request needs a new token
	c.token = "revoked"

	get(3)
	get(4)
}

func TestOpenAPIDevices(t *testing.T) {
	c := newOpenController(t)
	c.rows["devices"] = []map[string]any{
		{"type": "gateway", "mac": "AA", "name": "router", "model": "ER605 v2.0", "modelName": "ER605", "status": 1, "detailStatus": 14},
		{"type": "switch", "mac": "BB", "name": "switch", "modelName": "SG2008"},
		{"type": "switch", "mac": "CC", "name": "agile"},
		{"type": "ap", "mac": "DD", "name": "ap"},
	}
	c.details = map[string]any{
		"gateways/AA":            map[string]any{"showModel": "ER605 v2.0", "uptime": "1day", "cpuUtil": 3},
		"gateways/AA/lan-status": []any{map[string]any{"lanName": "LAN", "vlan": 1, "ip": "192.0.2.1"}},
		"switches/BB":            map[string]any{"model": "SG2008 v4.0", "hwVersion": "4.0"},
		"switches/CC":            -39742,
		"switches/es/CC":         map[string]any{"hwVersion": "1.0"},
		"aps/DD":                 map[string]any{"status": 14, "statusCategory": 1, "uptimeLong": 60},
	}
	client := newOpenClient(t, c, OpenAPICredentials{APIKey: testAPIKey})

	devices, err := client.GetDevices(false)
	if err != nil {
		t.Fatal(err)
	}

	d := *devices
	if len(d) != 4 {
		t.Fatalf("%d devices", len(d))
	}

	if r := d[0]; r.Name != "router" || r.Site != testSiteID || r.Status != 14 || r.StatusCategory != 1 ||
		r.Model != "ER605" || r.ShowModel != "ER605 v2.0" || r.LanClientStats != nil {
		t.Errorf("gateway %+v", r)
	}

	devices, err = client.GetDevices(true)
	if err != nil {
		t.Fatal(err)
	}

	d = *devices
	if r := d[0]; r.Name != "router" || r.CPUUtil != 3 || len(r.LanClientStats) != 1 || r.LanClientStats[0].IP != "192.0.2.1" {
		t.Errorf("gateway without details: %+v", r)
	}

	if d[1].HwVersion != "4.0" || d[1].Model != "SG2008" || d[2].HwVersion != "1.0" {
		t.Errorf("switches without details: %+v", d[1:3])
	}

	if d[3].Status != 14 || d[3].StatusCategory != 1 || d[3].UptimeLong != 60 {
		t.Errorf("access point without details: %+v", d[3])
	}

	if err := client.GetDeviceDetails(&model.Device{Type: "olt", Mac: "EE"}); err == nil {
		t.Error("no error for an unknown type")
	}

	if err := client.GetDeviceDetails(&model.Device{Type: "ap", Mac: "EE"}); err == nil {
		t.Error("no error for a missing device")
	}
}

// Controller 6.3 with an ER7206 always answers lan-status with the general error -1.
func TestOpenAPIGatewayWithoutLanStatus(t *testing.T) {
	c := newOpenController(t)
	c.rows["lan-networks"] = []map[string]any{
		{"name": "LAN", "purpose": 1, "vlan": 1, "gatewaySubnet": "192.0.2.1/25"},
		{"name": "Guest", "purpose": 1, "vlan": 20, "gatewaySubnet": "192.0.2.129/25"},
		{"name": "Uplink", "purpose": 0, "vlan": 30}, // the gateway has no address in it
	}
	c.details = map[string]any{
		"gateways/AA":            map[string]any{"cpuUtil": 3},
		"gateways/AA/lan-status": -1,
	}
	client := newOpenClient(t, c, OpenAPICredentials{APIKey: testAPIKey})

	gateway := model.Device{Type: "gateway", Mac: "AA"}
	if err := client.GetDeviceDetails(&gateway); err != nil {
		t.Fatal(err)
	}

	want := []model.DeviceLanClientStat{
		{LanName: "LAN", Vlan: 1, IP: "192.0.2.1"},
		{LanName: "Guest", Vlan: 20, IP: "192.0.2.129"},
	}
	if gateway.CPUUtil != 3 || !slices.Equal(gateway.LanClientStats, want) {
		t.Errorf("gateway %+v", gateway)
	}

	// Any other failure, such as a missing permission, is not hidden.
	c.details["gateways/AA/lan-status"] = -1005
	if err := client.GetDeviceDetails(&gateway); err == nil {
		t.Error("no error")
	}
}

func TestOpenAPIClients(t *testing.T) {
	for _, count := range []int{0, 1, 100, 250} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			c := newOpenController(t)
			c.rows["clients"] = rows(count)

			for i := range count {
				c.details["clients/"+strconv.Itoa(i)] = map[string]any{"hostName": "h" + strconv.Itoa(i)}
			}

			clients, err := newOpenClient(t, c, OpenAPICredentials{APIKey: testAPIKey}).GetClients(true)
			if err != nil {
				t.Fatal(err)
			}

			if len(*clients) != count {
				t.Fatalf("%d clients", len(*clients))
			}

			for i, cl := range *clients {
				if cl.Name != "n"+strconv.Itoa(i) || cl.HostName != "h"+strconv.Itoa(i) {
					t.Errorf("client %d: %q %q", i, cl.Name, cl.HostName)
				}
			}
		})
	}
}

func TestOpenAPIPagingEndsWhenRowsAreMissing(t *testing.T) {
	c := newOpenController(t)
	c.rows["clients"] = rows(120)
	client := newOpenClient(t, c, OpenAPICredentials{APIKey: testAPIKey})
	c.extra = 1

	clients, err := client.GetClients(false)
	if err != nil {
		t.Fatal(err)
	}

	if len(*clients) != 120 {
		t.Errorf("%d clients", len(*clients))
	}
}

func TestOpenAPINetworks(t *testing.T) {
	c := newOpenController(t)
	c.rows["lan-networks"] = []map[string]any{
		{
			"id": "n1", "name": "LAN", "purpose": 1, "vlan": 1, "gatewaySubnet": "192.0.2.1/24", "domain": "home.example",
			"dhcpSettingsVO":       map[string]any{"enable": true, "ipaddrStart": "192.0.2.10"},
			"lanNetworkIpv6Config": map[string]any{"proto": 2, "enable": 1},
		},
		// Controllers before 6.4 misspell the name of the IPv6 configuration.
		{"id": "n2", "name": "IoT", "purpose": 0, "lanNeworkIpv6Config": map[string]any{"proto": 1, "enable": 1}},
	}

	networks, err := newOpenClient(t, c, OpenAPICredentials{APIKey: testAPIKey}).GetNetworks()
	if err != nil {
		t.Fatal(err)
	}

	n := *networks
	if len(n) != 2 {
		t.Fatalf("%d networks", len(n))
	}

	if n[0].Site != testSiteID || n[0].Purpose != "interface" || n[0].Domain != "home.example" ||
		n[0].GatewaySubnet != "192.0.2.1/24" || !n[0].DhcpSettings.Enable || n[0].DhcpSettings.IpaddrStart != "192.0.2.10" ||
		n[0].LanNetworkIpv6Config != (model.NetworkLanNetworkIpv6Config{Proto: "SLAAC+Stateless DHCP", Enable: 1}) {
		t.Errorf("network %+v", n[0])
	}

	if n[1].Purpose != "vlan" || n[1].LanNetworkIpv6Config.Proto != "DHCPv6" {
		t.Errorf("network %+v", n[1])
	}
}

// Neither an error nor the verbose output has a credential in it.
func TestOpenAPICredentialsAreNotPrinted(t *testing.T) {
	c := newOpenController(t)

	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	stdout := os.Stdout
	os.Stdout = write

	for _, credentials := range []OpenAPICredentials{
		{APIKey: testAPIKey}, {ClientID: "id", ClientSecret: testSecret}, {APIKey: "AK-wrong"}, {ClientID: "id", ClientSecret: "wrongsecret"},
	} {
		_, _ = NewOpenAPIClient(c.URL, testSite, credentials, true, true)
	}

	os.Stdout = stdout

	write.Close()

	output, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}

	for _, credential := range []string{testAPIKey, `"` + testSecret + `"`, "AK-wrong", "wrongsecret"} {
		if strings.Contains(string(output), credential) {
			t.Errorf("%s was printed", credential)
		}
	}
}
