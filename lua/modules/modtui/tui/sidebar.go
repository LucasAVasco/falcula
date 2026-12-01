package tui

import (
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/sidebar"
	"github.com/LucasAVasco/falcula/service/enhanced"
	"github.com/LucasAVasco/falcula/service/manager"
)

func (t *Tui) getSidebar() *sidebar.Sidebar {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	if t.mainPage == nil {
		return nil
	}
	return t.mainPage.SideBar
}

// AddManagerToSidebar adds a manager to the sidebar
func (t *Tui) AddManagerToSidebar(man *manager.Manager) error {
	if sb := t.getSidebar(); sb != nil {
		return sb.AddManager(man)
	}
	return nil
}

// RemoveManagerFromSidebar removes a manager from the sidebar. Does not delete the manager, just removes the visual representation from the
// sidebar
func (t *Tui) RemoveManagerFromSidebar(man *manager.Manager) error {
	if sb := t.getSidebar(); sb != nil {
		return sb.RemoveManager(man)
	}
	return nil
}

// AddServiceToSidebar adds a service to a manager in the sidebar
func (t *Tui) AddServiceToSidebar(man *manager.Manager, svc *enhanced.EnhancedService) error {
	if sb := t.getSidebar(); sb != nil {
		return sb.AddService(man, svc)
	}
	return nil
}

// RemoveServiceFromSidebar removes a service from a manager in the sidebar. Does not delete the service or remove it from the manager, just
// removes the visual representation from the sidebar
func (t *Tui) RemoveServiceFromSidebar(man *manager.Manager, svc *enhanced.EnhancedService) error {
	if sb := t.getSidebar(); sb != nil {
		return sb.RemoveService(man, svc)
	}
	return nil
}

// UpdateServiceStatusInSidebar updates the status of a service in the sidebar
func (t *Tui) UpdateServiceStatusInSidebar(man *manager.Manager, svc *enhanced.EnhancedService) error {
	if sb := t.getSidebar(); sb != nil {
		return sb.UpdateServiceStatus(man, svc)
	}
	return nil
}

// RemoveAllManagersFromSidebar removes all managers from the sidebar. Does not delete the managers or its services, just removes the visual
// representation from the sidebar
func (t *Tui) RemoveAllManagersFromSidebar() {
	if sb := t.getSidebar(); sb != nil {
		sb.RemoveAllManagers()
	}
}
