// Package license is the enterprise half of the licence: it verifies the
// leases the licence service signs, checks in with that service, keeps the
// key, the lease and the last check-in in instance_settings, and answers the
// named feature checks internal/license defines. cmd/hearthkey-server wires a
// Client into the server as its license.Manager; no open package imports
// this one.
//
// The key is bound by the service to this instance's id. A check-in sends the
// key, the instance id, the server version and three counts, and nothing
// else, and gets back a lease: JSON signed with Ed25519, good for seven days,
// verified here against the public keys compiled into this build. Between
// check-ins every licence question is answered from the stored lease, in
// memory, and the state is computed from it whenever it is asked: no job
// moves an instance from licensed to grace to lapsed.
//
// An instance with no key never contacts anything.
package license
