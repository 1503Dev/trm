// Package uierr turns daemon error codes into localized errors.
package uierr

import (
	"errors"
	"fmt"

	"1503dev/trm/internal/i18n"
	"1503dev/trm/internal/protocol"
)

// Describe returns a localized error for a failed protocol response. detail
// is the string the daemon supplied (a session name or a system error).
// fallbackName is used when the daemon did not include a name.
func Describe(m *protocol.Message, fallbackName string) error {
	detail := m.ErrDetail
	if detail == "" {
		detail = fallbackName
	}
	switch m.ErrCode {
	case protocol.ErrSessionNotFound:
		return fmt.Errorf(i18n.T("err.sessionNotFound"), detail)
	case protocol.ErrSessionExists:
		return fmt.Errorf(i18n.T("err.sessionExists"), detail)
	case protocol.ErrInvalidName:
		return fmt.Errorf(i18n.T("err.invalidName"), detail)
	case protocol.ErrInvalidViews:
		return errors.New(i18n.T("err.viewsChanged"))
	case protocol.ErrSpawnFailed:
		return fmt.Errorf(i18n.T("err.spawn"), detail)
	case protocol.ErrUnauthorized:
		return errors.New(i18n.T("err.auth"))
	case protocol.ErrShuttingDown:
		return errors.New(i18n.T("err.unavailable"))
	case protocol.ErrNoParent:
		return fmt.Errorf(i18n.T("err.noParent"), detail)
	case protocol.ErrInternal:
		if detail == "" {
			detail = i18n.T("err.unknown")
		}
		return fmt.Errorf(i18n.T("err.internal"), detail)
	default:
		if detail == "" {
			detail = i18n.T("err.unknown")
		}
		return fmt.Errorf(i18n.T("err.internal"), detail)
	}
}
