package state

import (
	"testing"

	"github.com/juanfont/headscale/hscontrol/types"
	"github.com/juanfont/headscale/hscontrol/util"
	"github.com/stretchr/testify/require"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// loginPhone logs in a new iOS device as a browser login does: the pending
// registration holds the hostname and the OS, and no device model.
func loginPhone(t *testing.T, s *State, user types.UserID) types.NodeView {
	t.Helper()

	id := types.MustAuthID()
	require.NoError(t, s.SetAuthCacheEntry(id, types.NewRegisterAuthRequest(
		&types.RegistrationData{
			MachineKey: key.NewMachine().Public(),
			NodeKey:    key.NewNode().Public(),
			Hostname:   "localhost",
			Hostinfo:   &tailcfg.Hostinfo{Hostname: "localhost", OS: "iOS"},
		},
	)))

	node, _, err := s.HandleNodeFromAuthPath(id, user, nil, util.RegisterMethodOIDC)
	require.NoError(t, err)

	return node
}

func phoneMapRequest(node types.NodeView, model string) tailcfg.MapRequest {
	return tailcfg.MapRequest{
		NodeKey:  node.NodeKey(),
		DiscoKey: key.NewDisco().Public(),
		Hostinfo: &tailcfg.Hostinfo{
			Hostname:    "localhost",
			OS:          "iOS",
			DeviceModel: model,
		},
	}
}

// TestDeviceModelNamesNodeAfterLogin: a login brings no device model, so the
// name can only follow it from the first map request, which changes no
// hostname.
func TestDeviceModelNamesNodeAfterLogin(t *testing.T) {
	_, s, seed := persistTestSetup(t)

	existing, ok := s.GetNodeByID(seed)
	require.True(t, ok)

	user := existing.TypedUserID()

	name := func(id types.NodeID) string {
		t.Helper()

		node, ok := s.GetNodeByID(id)
		require.True(t, ok)

		row, err := s.DB().GetNodeByID(id)
		require.NoError(t, err)
		require.Equal(t, node.GivenName(), row.GivenName, "stored name")

		return node.GivenName()
	}

	first := loginPhone(t, s, user)
	require.Equal(t, "localhost", name(first.ID()))

	req := phoneMapRequest(first, "iPhone16,1")

	c, err := s.UpdateNodeFromMapRequest(first.ID(), req)
	require.NoError(t, err)
	require.Equal(t, "iphone-15-pro", name(first.ID()))
	require.Contains(t, c.PeersChanged, first.ID(), "peers must learn the name")

	c, err = s.UpdateNodeFromMapRequest(first.ID(), req)
	require.NoError(t, err)
	require.True(t, c.IsEmpty(), "the same report again changes nothing, got %+v", c)

	second := loginPhone(t, s, user)
	_, err = s.UpdateNodeFromMapRequest(
		second.ID(),
		phoneMapRequest(second, "iPhone16,1"),
	)
	require.NoError(t, err)
	require.Equal(t, "iphone-15-pro-1", name(second.ID()))

	// An admin's name stays through a new model, and "" gives the model back.
	_, _, err = s.RenameNode(first.ID(), "pocket")
	require.NoError(t, err)

	_, err = s.UpdateNodeFromMapRequest(
		first.ID(),
		phoneMapRequest(first, "iPhone17,3"),
	)
	require.NoError(t, err)
	require.Equal(t, "pocket", name(first.ID()))

	_, _, err = s.PatchNode(first.ID(), "", NodePatch{Name: new("")})
	require.NoError(t, err)
	require.Equal(t, "iphone-16", name(first.ID()))
}

// TestReloginKeepsDeviceModelName: a relogin brings no device model either,
// and must not turn the node back into "localhost".
func TestReloginKeepsDeviceModelName(t *testing.T) {
	_, s, seed := persistTestSetup(t)

	existing, ok := s.GetNodeByID(seed)
	require.True(t, ok)

	node := loginPhone(t, s, existing.TypedUserID())
	_, err := s.UpdateNodeFromMapRequest(
		node.ID(),
		phoneMapRequest(node, "iPhone16,1"),
	)
	require.NoError(t, err)

	id := types.MustAuthID()
	require.NoError(t, s.SetAuthCacheEntry(id, types.NewRegisterAuthRequest(
		&types.RegistrationData{
			MachineKey: node.MachineKey(),
			NodeKey:    key.NewNode().Public(),
			OldNodeKey: node.NodeKey(),
			Hostname:   "localhost",
			Hostinfo:   &tailcfg.Hostinfo{Hostname: "localhost", OS: "iOS"},
		},
	)))

	relogged, _, err := s.HandleNodeFromAuthPath(
		id,
		existing.TypedUserID(),
		nil,
		util.RegisterMethodOIDC,
	)
	require.NoError(t, err)
	require.Equal(t, node.ID(), relogged.ID())
	require.Equal(t, "iphone-15-pro", relogged.GivenName())
}
