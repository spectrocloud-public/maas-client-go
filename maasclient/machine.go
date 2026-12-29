/*
Copyright 2021 Spectro Cloud

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package maasclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
)

type Machines interface {
	List(ctx context.Context, params Params) ([]Machine, error)
	Machine(systemId string) Machine
	Allocator() MachineAllocator
}

type Machine interface {
	Get(ctx context.Context) (Machine, error)
	Delete(ctx context.Context) error
	MarkBroken(ctx context.Context, comment string) (Machine, error)
	// QueryPowerState asks MAAS to query the machine's power controller now.
	QueryPowerState(ctx context.Context) (string, error)
	// Events returns the machine's most recent MAAS events, newest first.
	Events(ctx context.Context, limit int) ([]Event, error)
	Releaser() MachineReleaser
	Modifier() MachineModifier
	Deployer() MachineDeployer
	SystemID() string
	FQDN() string
	Zone() Zone
	PowerState() string
	// PowerType returns the power management type (e.g., "ipmi", "manual", "virsh")
	PowerType() string
	Hostname() string
	IPAddresses() []net.IP
	State() string
	OSSystem() string
	DeployedInMemory() bool
	DistroSeries() string
	SwapSize() int
	PowerManagerOn() PowerManagerOn
	// BootInterfaceID returns the ID of the boot interface, or empty string if not available
	BootInterfaceID() string
	// TotalStorageGB returns total storage in GB using decimal units (as MAAS reports)
	TotalStorageGB() float64
	// GetBootInterfaceType returns the type of the boot interface ("physical", "bridge", "bond", etc.)
	GetBootInterfaceType() string
	// ResourcePoolName returns the name of the resource pool, or empty string if not available
	ResourcePoolName() string
	// ZoneName returns the name of the zone, or empty string if not available
	ZoneName() string
	// BootInterfaceName returns the name of the boot interface, or empty string if not available
	BootInterfaceName() string
	// Tags returns the list of tag names applied to this machine, if available
	Tags() []string
	// Parent returns the parent system_id when power_type is "lxd", or empty string otherwise
	Parent() string
}

type PowerManagerOn interface {
	WithPowerOnComment(comment string) PowerManagerOn
	PowerOn(ctx context.Context) (Machine, error)
}

type MachineReleaser interface {
	Release(ctx context.Context) (Machine, error)
	WithErase() MachineReleaser
	WithQuickErase() MachineReleaser
	WithSecureErase() MachineReleaser
	WithForce() MachineReleaser
	WithComment(comment string) MachineReleaser
}

type MachineModifier interface {
	SetSwapSize(size int) MachineModifier
	SetHostname(hostname string) MachineModifier
	Update(ctx context.Context) (Machine, error)
}

type MachineAllocator interface {
	Allocate(ctx context.Context) (Machine, error)
	WithZone(zone string) MachineAllocator
	WithSystemID(id string) MachineAllocator
	WithName(name string) MachineAllocator
	WithCPUCount(cpuCount int) MachineAllocator
	WithMemory(memory int) MachineAllocator
	WithTags(tags []string) MachineAllocator
	WithResourcePool(pool string) MachineAllocator
	// WithNotPod excludes pod-backed VM hosts (e.g., LXD/virsh) when true
	WithNotPod(notPod bool) MachineAllocator
	// WithNotPodType excludes a specific pod type (e.g., "lxd")
	WithNotPodType(podType string) MachineAllocator
}

type MachineDeployer interface {
	SetOSSystem(ossytem string) MachineDeployer
	SetUserData(userdata string) MachineDeployer
	SetDistroSeries(distroseries string) MachineDeployer
	SetRegisterVMHost(registerVMHost bool) MachineDeployer
	SetAgentName(agentName string) MachineDeployer
	SetEphemeralDeploy(ephemeralDeploy bool) MachineDeployer
	Deploy(ctx context.Context) (Machine, error)
}

type machines struct {
	Controller
}

func (m *machines) WithTags(tags []string) MachineAllocator {
	for _, tag := range tags {
		m.params.Add(TagKey, tag)
	}
	return m
}

func (m *machines) Allocate(ctx context.Context) (Machine, error) {
	res, err := m.client.Post(ctx, m.apiPath, m.params.Values())
	if err != nil {
		return nil, err
	}

	var obj *machine
	err = unMarshalJson(res, &obj)
	if err != nil {
		return nil, err
	}

	return m.machineToInterface(obj), nil
}

func (m *machines) WithZone(zone string) MachineAllocator {
	m.params.Set(ZoneKey, zone)
	return m
}

func (m *machines) WithSystemID(id string) MachineAllocator {
	m.params.Set(SystemIDKey, id)
	return m
}

func (m *machines) WithName(name string) MachineAllocator {
	m.params.Set(NameKey, name)
	return m
}

func (m *machines) WithCPUCount(cpuCount int) MachineAllocator {
	m.params.Set(CPUCountKey, strconv.Itoa(cpuCount))
	return m
}

func (m *machines) WithMemory(memory int) MachineAllocator {
	m.params.Set(MemoryKey, strconv.Itoa(memory))
	return m
}

func (m *machines) WithResourcePool(pool string) MachineAllocator {
	m.params.Set(PoolLabel, pool)
	return m
}

func (m *machines) WithNotPod(notPod bool) MachineAllocator {
	if notPod {
		m.params.Set(NotPodKey, TrueKey)
	}
	return m
}

func (m *machines) WithNotPodType(podType string) MachineAllocator {
	if podType != "" {
		m.params.Set(NotPodTypeKey, podType)
	}
	return m
}

func (m *machines) List(ctx context.Context, params Params) ([]Machine, error) {
	res, err := m.client.Get(ctx, m.apiPath, m.params.Values())
	if err != nil {
		return nil, err
	}

	var obj []*machine
	err = unMarshalJson(res, &obj)
	if err != nil {
		return nil, err
	}

	return m.machineSliceToInterface(obj), nil
}

func (m *machines) machineSliceToInterface(in []*machine) []Machine {
	var out []Machine
	for _, machine := range in {
		out = append(out, m.machineToInterface(machine))
	}
	return out
}

func (m *machines) machineToInterface(in *machine) Machine {
	in.client = m.client
	in.apiPath = fmt.Sprintf("/machines/%s/", in.systemID)
	in.params = ParamsBuilder()
	return in
}

func (m *machines) Machine(systemId string) Machine {
	return &machine{
		Controller: Controller{
			client:  m.client,
			apiPath: fmt.Sprintf("/machines/%s/", systemId),
			params:  ParamsBuilder(),
		},
		// systemID must be explicitly set here. Without it, SystemID() returns empty string.
		// This caused a bug where Compose() returned machines with empty SystemID, preventing the
		// providerID from being saved.
		systemID: systemId,
	}
}

func (m *machines) Allocator() MachineAllocator {
	m.params.Reset()
	m.params.Set(Operation, OperationAllocate)
	return m
}

type machine struct {
	Controller
	systemID          string
	fqdn              string
	zone              *zone
	pool              *resourcePool
	powerState        string
	powerType         string // Power management type (e.g., ipmi, manual, virsh)
	hostname          string
	ipaddresses       []net.IP
	state             string
	osSystem          string
	distroSeries      string
	swapSize          int
	bootInterfaceID   string
	bootInterfaceType string   // Type of boot interface (physical, bridge, bond, etc.)
	bootInterfaceName string   // Name of boot interface (e.g., enp2s0)
	memory            int      // Memory in MB
	storageMBDecimal  float64  // Total storage in decimal MB as reported by MAAS (e.g., 250059.35)
	tags              []string // Tag names applied to the machine (if provided by MAAS)
	parentSystemID    string   // Parent system_id for LXD VMs
	ephemeralDeploy   bool     // Machine will be deployed in memory even if it has disks
}

func (m *machine) PowerManagerOn() PowerManagerOn {
	m.params.Reset()
	return m
}

func (m *machine) WithPowerOnComment(comment string) PowerManagerOn {
	m.params.Set(CommentKey, url.QueryEscape(comment))
	return m
}

func (m *machine) PowerOn(ctx context.Context) (Machine, error) {
	res, err := m.client.Post(context.TODO(), fmt.Sprintf("%s%s", m.apiPath, "op-power_on"), m.params.Values())
	if err != nil {
		return m, err
	}

	return m, unMarshalJson(res, &m)
}

func (m *machine) SetOSSystem(ossytem string) MachineDeployer {
	m.params.Set(OSSystemKey, ossytem)
	return m
}

func (m *machine) SetUserData(userdata string) MachineDeployer {
	m.params.Set(UserDataKey, userdata)
	return m
}

func (m *machine) SetDistroSeries(distroseries string) MachineDeployer {
	m.params.Set(DistroSeriesKey, distroseries)
	return m
}

func (m *machine) SetRegisterVMHost(registerVMHost bool) MachineDeployer {
	m.params.Set(RegisterVMHostKey, strconv.FormatBool(registerVMHost))
	return m
}

func (m *machine) SetEphemeralDeploy(ephemeralDeploy bool) MachineDeployer {
	m.params.Set(EphemeralDeployKey, strconv.FormatBool(ephemeralDeploy))
	return m
}

func (m *machine) SetAgentName(agentName string) MachineDeployer {
	m.params.Set(AgentNameKey, agentName)
	return m
}

func (m *machine) Deploy(ctx context.Context) (Machine, error) {
	res, err := m.client.Post(ctx, m.apiPath, m.params.Values())
	if err != nil {
		return nil, err
	}

	return m, unMarshalJson(res, &m)
}

func (m *machine) Deployer() MachineDeployer {
	m.params.Reset()
	m.params.Set(Operation, OperationDeploy)
	return m
}

func (m *machine) Modifier() MachineModifier {
	m.params.Reset()
	return m
}

func (m *machine) SetSwapSize(size int) MachineModifier {
	m.params.Set(SwapSizeKey, strconv.Itoa(size))
	return m
}

func (m *machine) SetHostname(hostname string) MachineModifier {
	m.params.Set(HostnameKey, hostname)
	return m
}

func (m *machine) Update(ctx context.Context) (Machine, error) {
	res, err := m.client.PutParams(ctx, m.apiPath, m.params.Values())
	if err != nil {
		return m, err
	}

	err = unMarshalJson(res, &m)
	return m, err
}

func (m *machine) Allocator() MachineAllocator {
	panic("implement me")
}

func (m *machine) WithErase() MachineReleaser {
	m.params.Set(EraseKey, TrueKey)
	return m
}

func (m *machine) WithQuickErase() MachineReleaser {
	m.params.Set(QuickEraseKey, TrueKey)
	return m
}

func (m *machine) WithSecureErase() MachineReleaser {
	m.params.Set(SecureEraseKey, TrueKey)
	return m
}

func (m *machine) WithForce() MachineReleaser {
	m.params.Set(ForceKey, TrueKey)
	return m
}

func (m *machine) WithComment(comment string) MachineReleaser {
	m.params.Set(CommentKey, url.QueryEscape(comment))
	return m
}

func (m *machine) Releaser() MachineReleaser {
	m.params.Reset()
	m.params.Set(Operation, OperationReleaseMachine)
	return m
}

func (m *machine) Get(ctx context.Context) (Machine, error) {
	res, err := m.client.Get(ctx, m.apiPath, m.params.Values())
	if err != nil {
		return nil, err
	}

	return m, unMarshalJson(res, &m)
}

func (m *machine) Delete(ctx context.Context) error {
	res, err := m.client.Delete(ctx, m.apiPath, m.params.Values())
	if err != nil {
		return err
	}

	return unMarshalJson(res, nil)
}

// QueryPowerState asks MAAS to query the machine's power controller (BMC, or
// the hypervisor for a VM) now and returns the state it reports: "on", "off" or
// "unknown"/"error". Unlike PowerState, which returns the value MAAS last
// stored, this is a live read; MAAS may take up to 30s while the power
// controller answers. It does not change the machine. When the power controller
// does not answer, MAAS replies with an error status, available through
// HTTPStatus (commonly 503).
func (m *machine) QueryPowerState(ctx context.Context) (string, error) {
	res, err := m.client.Get(ctx, m.apiPath+"op-query_power_state", url.Values{})
	if err != nil {
		return "", err
	}
	var reply struct {
		State string `json:"state"`
	}
	if err := unMarshalJson(res, &reply); err != nil {
		return "", err
	}
	if reply.State == "" {
		return "", fmt.Errorf("power state reply for machine %s has no state", m.systemID)
	}
	return reply.State, nil
}

// MarkBroken marks the machine Broken with an optional comment.
//
// On a powered-on machine MAAS releases it first, which powers it off. Callers
// should use this only for a machine that failed to deploy.
func (m *machine) MarkBroken(ctx context.Context, comment string) (Machine, error) {
	// Build the POST parameters locally: keeping op=mark_broken on the
	// machine would turn a later Get into a GET for a POST-only operation.
	params := ParamsBuilder().Set(Operation, OperationMarkBroken)
	if comment != "" {
		params.Set(CommentKey, comment)
	}
	m.params.Reset()
	res, err := m.client.Post(ctx, m.apiPath, params.Values())
	if err != nil {
		return m, err
	}
	return m, unMarshalJson(res, &m)
}

func (m *machine) Release(ctx context.Context) (Machine, error) {
	res, err := m.client.Post(ctx, m.apiPath, m.params.Values())
	if err != nil {
		return nil, err
	}

	return m, unMarshalJson(res, &m)
}

func (m *machine) SystemID() string {
	return m.systemID
}

func (m *machine) FQDN() string {
	return m.fqdn
}

func (m *machine) Zone() Zone {
	return m.zone
}

func (m *machine) PowerState() string {
	return m.powerState
}

func (m *machine) PowerType() string {
	return m.powerType
}

func (m *machine) Hostname() string {
	return m.hostname
}

func (m *machine) IPAddresses() []net.IP {
	return m.ipaddresses
}

func (m *machine) State() string {
	return m.state
}

func (m *machine) OSSystem() string {
	return m.osSystem
}

func (m *machine) DistroSeries() string {
	return m.distroSeries
}

func (m *machine) DeployedInMemory() bool {
	return m.ephemeralDeploy
}
func (m *machine) SwapSize() int {
	return m.swapSize
}

func (m *machine) BootInterfaceID() string {
	return m.bootInterfaceID
}

// TotalStorageGB returns total storage in GB using decimal units (as MAAS reports)
func (m *machine) TotalStorageGB() float64 {
	// MAAS storage field is in decimal MB (e.g., 250059.350016)
	// Convert MB (decimal) to GB (decimal) by dividing by 1000
	if m.storageMBDecimal <= 0 {
		return 0
	}
	return m.storageMBDecimal / 1000.0
}

// GetBootInterfaceType returns the type of the boot interface
func (m *machine) GetBootInterfaceType() string {
	return m.bootInterfaceType
}

// ResourcePoolName returns the name of the resource pool
func (m *machine) ResourcePoolName() string {
	if m.pool == nil {
		return ""
	}
	return m.pool.Name()
}

// ZoneName returns the name of the zone
func (m *machine) ZoneName() string {
	if m.zone == nil {
		return ""
	}
	return m.zone.Name()
}

// BootInterfaceName returns the name of the boot interface
func (m *machine) BootInterfaceName() string {
	return m.bootInterfaceName
}

// Tags returns the tag names applied to this machine, if available
func (m *machine) Tags() []string {
	return m.tags
}

// Parent returns the parent system_id when power_type is "lxd", or empty string otherwise
func (m *machine) Parent() string {
	if m.powerType == "lxd" {
		return m.parentSystemID
	}
	return ""
}

func (m *machine) UnmarshalJSON(data []byte) error {
	des := &struct {
		SystemID      string        `json:"system_id"`
		FQDNLabel     string        `json:"fqdn"`
		Zone          *zone         `json:"zone"`
		Pool          *resourcePool `json:"pool"`
		PowerState    string        `json:"power_state"`
		PowerType     string        `json:"power_type"`
		Hostname      string        `json:"hostname"`
		IpAddresses   []string      `json:"ip_addresses"`
		State         string        `json:"status_name"`
		OSSystem      string        `json:"osystem"`
		DistroSeries  string        `json:"distro_series"`
		SwapSize      int           `json:"swap_size"`
		Memory        int           `json:"memory"`
		Storage       float64       `json:"storage"`
		BootInterface struct {
			ID       int      `json:"id"`
			Type     string   `json:"type"`
			Name     string   `json:"name"`
			Children []string `json:"children"`
		} `json:"boot_interface"`
		Parent struct {
			SystemID string `json:"system_id"`
		} `json:"parent"`
		TagNames  []string `json:"tag_names"`
		TagsField []string `json:"tags"`
	}{}

	err := json.Unmarshal(data, des)
	if err != nil {
		return err
	}

	m.systemID = des.SystemID
	m.fqdn = des.FQDNLabel
	m.zone = des.Zone
	m.pool = des.Pool
	m.powerState = des.PowerState
	m.powerType = des.PowerType
	m.hostname = des.Hostname
	for _, ipAddress := range des.IpAddresses {
		m.ipaddresses = append(m.ipaddresses, net.ParseIP(ipAddress))
	}
	m.state = des.State
	m.osSystem = des.OSSystem
	m.distroSeries = des.DistroSeries
	m.swapSize = des.SwapSize
	m.memory = des.Memory
	m.storageMBDecimal = des.Storage
	m.parentSystemID = des.Parent.SystemID

	// Populate tags if present under either field name
	if len(des.TagsField) > 0 {
		m.tags = append([]string{}, des.TagsField...)
	} else if len(des.TagNames) > 0 {
		m.tags = append([]string{}, des.TagNames...)
	}

	// Handle boot interface
	if des.BootInterface.ID != 0 {
		m.bootInterfaceID = fmt.Sprintf("%d", des.BootInterface.ID)
		m.bootInterfaceName = des.BootInterface.Name

		// Simple rule: children present = bridge, children empty/absent = physical
		if len(des.BootInterface.Children) > 0 {
			m.bootInterfaceType = "bridge"
		} else {
			m.bootInterfaceType = "physical"
		}
	}

	return nil
}

func NewMachinesClient(client *authenticatedClient) Machines {
	return &machines{Controller{
		client:  client,
		apiPath: "/machines/",
		params:  ParamsBuilder(),
	}}
}

// Event is one entry of a machine's MAAS event log, as listed by the events
// API (GET /events/?op=query&id=<system_id>). Created is MAAS's display string
// (for example "Tue, 29 Dec. 2026 06:26:37") with no time zone: order events by
// ID, or keep the order Events returns, never by Created.
type Event struct {
	ID          int    `json:"id"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Level       string `json:"level"`
	Created     string `json:"created"`
}

// Events returns up to limit of the machine's most recent MAAS events, newest
// first. The event log records actions the machine's status may not show: a
// release that MAAS refused (for example a pod VM whose LXD host is
// unreachable) logs a "Releasing" event while the status stays Deployed. A
// limit of zero or less uses the MAAS default (100).
//
// The query sends no level, so MAAS returns its default: INFO and above. That
// includes status events such as Releasing and Deployed; DEBUG events are not
// returned. Order by ID, not Created (see Event).
func (m *machine) Events(ctx context.Context, limit int) ([]Event, error) {
	params := url.Values{}
	params.Set("op", "query")
	params.Set("id", m.systemID)
	if limit > 0 {
		params.Set("limit", strconv.Itoa(limit))
	}
	res, err := m.client.Get(ctx, "/events/", params)
	if err != nil {
		return nil, err
	}
	var reply struct {
		Events []Event `json:"events"`
	}
	if err := unMarshalJson(res, &reply); err != nil {
		return nil, err
	}
	return reply.Events, nil
}
