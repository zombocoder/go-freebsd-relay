package relay

import (
	"fmt"
	"strconv"
	"strings"
)

func matchCount(kind, name string, n int) error {
	switch {
	case n == 0:
		return &OpError{Operation: "resolve", Object: fmt.Sprintf("%s %q", kind, name), Err: ErrNotFound}
	case n > 1:
		return &OpError{Operation: "resolve", Object: fmt.Sprintf("%s %q", kind, name),
			Message: fmt.Sprintf("%d matches", n), Err: ErrAmbiguousReference}
	}
	return nil
}

// tableNameMatches reports whether a relayd table name matches a reference
// name. relayd instantiates each table a relay or redirect forwards to as
// "<name>:<port>", so "web" matches "web:80" as well as "web".
func tableNameMatches(actual, ref string) bool {
	if actual == ref {
		return true
	}
	// The port is after the last ':'; a table name may itself contain ':'.
	i := strings.LastIndexByte(actual, ':')
	if i < 0 || actual[:i] != ref {
		return false
	}
	port := actual[i+1:]
	_, err := strconv.ParseUint(port, 10, 16)
	return err == nil
}

func emptyRef(opName string) error {
	return &OpError{Operation: opName, Message: "reference has neither ID nor name", Err: ErrNotFound}
}

// resolveHost finds a host by ID, or by name (and table name, if given).
func resolveHost(s *Summary, ref HostRef, opName string) (Host, error) {
	if ref.ID != nil {
		for _, h := range s.Hosts {
			if h.ID == *ref.ID {
				return h, nil
			}
		}
		return Host{}, &OpError{Operation: opName, Object: refName(ref.ID, ""), Err: ErrNotFound}
	}
	if ref.Name == "" {
		return Host{}, emptyRef(opName)
	}
	tableName := map[uint32]string{}
	for _, t := range s.Tables {
		tableName[t.ID] = t.Name
	}
	var found []Host
	for _, h := range s.Hosts {
		if h.Name == ref.Name && (ref.Table == "" || tableNameMatches(tableName[h.TableID], ref.Table)) {
			found = append(found, h)
		}
	}
	if len(found) == 0 {
		return Host{}, &OpError{Operation: opName, Object: fmt.Sprintf("host %q", ref.Name),
			Message: "not found (hosts of disabled tables are not reported by relayd; use the host ID)", Err: ErrNotFound}
	}
	if err := matchCount("host", ref.Name, len(found)); err != nil {
		return Host{}, err
	}
	return found[0], nil
}

// resolveTable finds a table by ID or name.
func resolveTable(s *Summary, ref TableRef, opName string) (Table, error) {
	if ref.ID == nil && ref.Name == "" {
		return Table{}, emptyRef(opName)
	}
	var found []Table
	for _, t := range s.Tables {
		if (ref.ID != nil && t.ID == *ref.ID) || (ref.ID == nil && tableNameMatches(t.Name, ref.Name)) {
			found = append(found, t)
		}
	}
	if err := matchCount("table", refName(ref.ID, ref.Name), len(found)); err != nil {
		return Table{}, err
	}
	return found[0], nil
}

// resolveRedirect finds a redirect by ID or name.
func resolveRedirect(s *Summary, ref RedirectRef, opName string) (Redirect, error) {
	if ref.ID == nil && ref.Name == "" {
		return Redirect{}, emptyRef(opName)
	}
	var found []Redirect
	for _, r := range s.Redirects {
		if (ref.ID != nil && r.ID == *ref.ID) || (ref.ID == nil && r.Name == ref.Name) {
			found = append(found, r)
		}
	}
	if err := matchCount("redirect", refName(ref.ID, ref.Name), len(found)); err != nil {
		return Redirect{}, err
	}
	return found[0], nil
}
