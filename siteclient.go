// Package omadaclient is a client for the web API of a TP-Link Omada controller.
package omadaclient

import (
	"encoding/json"
	"strconv"

	"github.com/kwitsch/omadaclient/httpclient"
	"github.com/kwitsch/omadaclient/log"
	"github.com/kwitsch/omadaclient/model"
)

// SiteClient reads the data of one site. It logs in when a method needs it. It is not safe for concurrent use.
type SiteClient struct {
	url      string
	siteName string
	username string
	password string
	http     *httpclient.HttpClient
	omadaId  string
	siteId   string
	headers  map[string]string
	l        *log.Log
}

var empty = map[string]string{}

// tokenKey is the name of the header with the session token.
//
//nolint:gosec // the name of the header, not a token
const tokenKey string = "Csrf-Token"

// NewSiteClient connects to a controller and looks up the site.
//
//   - url: address of the controller, for example https://192.168.0.2
//   - siteName: name of the site as the web interface shows it; empty for the site with the ID "Default"
//   - username, password: login, preferably of a separate user for API access
//   - skipVerify: accept any TLS certificate; needed for an IP address as url or a self-signed certificate
//   - verbose: print every request and response, including session tokens; only for debugging
func NewSiteClient(url, siteName, username, password string, skipVerify, verbose bool) (*SiteClient, error) {
	l := log.New("SiteClient", verbose)

	l.V("New")

	http, err := httpclient.NewClient(url, skipVerify, verbose)
	if err != nil {
		return nil, l.E(err)
	}

	result := SiteClient{
		url:      url,
		siteName: siteName,
		username: username,
		password: password,
		http:     http,
		l:        l,
		siteId:   "Default",
		headers:  map[string]string{},
	}

	ai, err := result.GetApiInfo()
	if err != nil {
		return nil, result.l.E(err)
	}

	if ai.OmadacId == "" {
		return nil, result.l.E("Couldn't obtain Omada ID.")
	}

	result.omadaId = ai.OmadacId

	if err := result.findSite(); err != nil {
		result.Close()

		return nil, err
	}

	if err := result.EndSession(); err != nil {
		return nil, result.l.E(err)
	}

	return &result, nil
}

// findSite looks up the ID of the site with the configured name.
func (c *SiteClient) findSite() error {
	if c.siteName == "" {
		return nil
	}

	user, err := c.GetUserInfo()
	if err != nil {
		return err
	}

	c.l.V("SiteName:", c.siteName)

	for _, site := range user.Privilege.Sites {
		if site.Name == c.siteName {
			c.siteId = site.Key
			c.l.V("SiteId:", c.siteId)

			return nil
		}
	}

	return c.l.E("Site " + c.siteName + " is not available for user " + c.username)
}

// Close ends the current session. The client can still be used afterwards: the next request logs in again.
func (c *SiteClient) Close() {
	c.l.V("Close")

	if err := c.EndSession(); err != nil {
		_ = c.l.E(err)
	}
}

// StartSession logs in unless there is an active session. The other methods call it when they need it.
func (c *SiteClient) StartSession() error {
	c.l.V("StartSession")

	if c.HasActiveSession() {
		return nil
	}

	body, err := json.Marshal(map[string]string{"username": c.username, "password": c.password})
	if err != nil {
		return c.l.E(err)
	}

	var result model.Login
	if err := c.http.PostD(c.getPath("login"), string(body), c.headers, empty, &result); err != nil {
		return c.l.E(err)
	}

	if result.Token == "" {
		return c.l.E("Couldn't obtain login token.")
	}

	c.setToken(result.Token)

	return nil
}

// EndSession logs out if there is an active session.
func (c *SiteClient) EndSession() error {
	c.l.V("EndSession")

	if !c.HasActiveSession() {
		return nil
	}

	if _, err := c.http.Post(c.getPath("logout"), "", c.headers, empty); err != nil {
		return c.l.E(err)
	}

	c.removeToken()

	return nil
}

// HasActiveSession asks the controller whether the current session is still valid.
func (c *SiteClient) HasActiveSession() bool {
	if !c.hasToken() {
		return false
	}

	var result model.LoginStatus
	if err := c.http.GetD(c.getPath("loginStatus"), "", c.headers, empty, &result); err != nil {
		c.removeToken()
		_ = c.l.E(err)

		return false
	}

	if !result.Login {
		c.removeToken()
	}

	return result.Login
}

// GetApiInfo returns the version and the ID of the controller. It needs no login.
func (c *SiteClient) GetApiInfo() (*model.ApiInfo, error) {
	c.l.V("ApiInfo")

	var result model.ApiInfo

	if err := c.http.GetD("/api/info", "", c.headers, empty, &result); err != nil {
		return nil, c.l.E(err)
	}

	c.l.ReturnSuccess()

	return &result, nil
}

// GetUserInfo returns the user of the current session.
func (c *SiteClient) GetUserInfo() (*model.UsersCurrent, error) {
	c.l.V("GetUserInfo")

	if err := c.ensureLoggedIn(); err != nil {
		return nil, c.l.E(err)
	}

	var result model.UsersCurrent
	if err := c.http.GetD(c.getPath("users/current"), "", c.headers, empty, &result); err != nil {
		return nil, c.l.E(err)
	}

	c.l.Return(result)

	return &result, nil
}

// GetDevices returns the devices of the site. With detailed it calls GetDeviceDetails for each of them.
func (c *SiteClient) GetDevices(detailed bool) (*[]model.Device, error) {
	c.l.V("Devices")

	if err := c.ensureLoggedIn(); err != nil {
		return nil, c.l.E(err)
	}

	var devices []model.Device
	if err := c.http.GetD(c.getSitesPath("devices"), "", c.headers, empty, &devices); err != nil {
		return nil, c.l.E(err)
	}

	result := []model.Device{}

	for i, d := range devices {
		if d.Site == c.siteId {
			if detailed {
				if err := c.GetDeviceDetails(&devices[i]); err != nil {
					return nil, c.l.E(err)
				}
			}

			result = append(result, devices[i])
		}
	}

	c.l.Return(result)

	return &result, nil
}

// GetDeviceDetails adds the details to device, which needs at least Type and Mac.
// It knows the types switch, gateway and ap; any other type is an error.
func (c *SiteClient) GetDeviceDetails(device *model.Device) error {
	c.l.V("GetDeviceDetails")

	if err := c.ensureLoggedIn(); err != nil {
		return c.l.E(err)
	}

	var dtype string

	switch device.Type {
	case "switch":
		dtype = "switches"
	case "gateway":
		dtype = "gateways"
	case "ap":
		dtype = "eaps"
	default:
		return c.l.E("Unknown device type: " + device.Type)
	}

	if err := c.http.GetD(c.getSitesPath(dtype+"/"+device.Mac), "", c.headers, empty, device); err != nil {
		return c.l.E(err)
	}

	c.l.Return(*device)

	return nil
}

// GetClients returns the active clients of the site. With detailed it calls GetClientDetails for each of them.
func (c *SiteClient) GetClients(detailed bool) (*[]model.Client, error) {
	c.l.V("GetClients")

	if err := c.ensureLoggedIn(); err != nil {
		return nil, c.l.E(err)
	}

	clients := []model.Client{}
	page := uint(1)
	total := uint(1)
	params := map[string]string{
		"currentPageSize": "10",
	}

	for uint(len(clients)) < total {
		params["currentPage"] = strconv.FormatUint(uint64(page), 10)

		var hres model.Clients
		if err := c.http.GetD(c.getSitesPath("clients"), "", c.headers, params, &hres); err != nil {
			return nil, c.l.E(err)
		}

		// The list can shrink while its pages are read.
		if len(hres.Data) == 0 {
			break
		}

		clients = append(clients, hres.Data...)
		page = hres.CurrentPage + 1
		total = hres.TotalRows
	}

	if detailed {
		for i := range clients {
			if err := c.GetClientDetails(&clients[i]); err != nil {
				return nil, c.l.E(err)
			}
		}
	}

	c.l.Return(clients)

	return &clients, nil
}

// GetClientDetails adds the details to client, which needs at least Mac.
func (c *SiteClient) GetClientDetails(client *model.Client) error {
	c.l.V("GetClientDetails")

	if err := c.ensureLoggedIn(); err != nil {
		return c.l.E(err)
	}

	if err := c.http.GetD(c.getSitesPath("clients/"+client.Mac), "", c.headers, empty, client); err != nil {
		return c.l.E(err)
	}

	c.l.Return(*client)

	return nil
}

// GetNetworks returns the LAN networks of the site.
func (c *SiteClient) GetNetworks() (*[]model.Network, error) {
	c.l.V("GetNetworks")

	if err := c.ensureLoggedIn(); err != nil {
		return nil, c.l.E(err)
	}

	networks := []model.Network{}
	page := uint(1)
	total := uint(1)
	params := map[string]string{
		"currentPageSize": "10",
	}

	for uint(len(networks)) < total {
		params["currentPage"] = strconv.FormatUint(uint64(page), 10)

		var hres model.Networks
		if err := c.http.GetD(c.getSitesPath("setting/lan/networks"), "", c.headers, params, &hres); err != nil {
			return nil, c.l.E(err)
		}

		// The list can shrink while its pages are read.
		if len(hres.Data) == 0 {
			break
		}

		networks = append(networks, hres.Data...)

		page = hres.CurrentPage + 1
		total = hres.TotalRows
	}

	result := []model.Network{}

	for _, d := range networks {
		if d.Site == c.siteId {
			result = append(result, d)
		}
	}

	c.l.Return(result)

	return &result, nil
}

func (c *SiteClient) getPath(endPoint string) string {
	return "/" + c.omadaId + "/api/v2/" + endPoint
}

func (c *SiteClient) getSitesPath(endPoint string) string {
	return c.getPath("sites/" + c.siteId + "/" + endPoint)
}

func (c *SiteClient) hasToken() bool {
	_, ok := c.headers[tokenKey]

	return ok
}

func (c *SiteClient) setToken(token string) {
	c.headers[tokenKey] = token
}

func (c *SiteClient) removeToken() {
	delete(c.headers, tokenKey)
}

func (c *SiteClient) ensureLoggedIn() error {
	if c.HasActiveSession() {
		return nil
	}

	return c.StartSession()
}
