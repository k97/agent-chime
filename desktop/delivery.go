package main

import "github.com/777genius/agent-notifications/desktop/settings"

// LoadDelivery returns the Delivery page of agent ("" for all agents), read
// where the Sounds screen of that agent reads: Pi from its own file.
func (a *App) LoadDelivery(agent string) (settings.Delivery, error) {
	root, file, err := a.screen(agent)
	if err != nil {
		return settings.Delivery{}, err
	}
	if agent == "pi" {
		return settings.LoadDeliveryIn(file, root, goos)
	}
	return settings.LoadDelivery(root, agent, goos)
}

// SaveDelivery applies changes to the Delivery settings of agent read at revision.
func (a *App) SaveDelivery(agent, revision string, changes []settings.DeliveryChange) (settings.Delivery, error) {
	root, file, err := a.screen(agent)
	if err != nil {
		return settings.Delivery{}, err
	}
	if agent == "pi" {
		return settings.SaveDeliveryIn(file, root, goos, revision, changes)
	}
	return settings.SaveDelivery(root, agent, goos, revision, changes)
}
