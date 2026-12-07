package clerkwebhook

import "github.com/gofiber/fiber/v3"

type eventKey struct{}

// SetEvent stores the verified webhook event for the handler.
func SetEvent(c fiber.Ctx, ev ClerkEvent) {
	c.Locals(eventKey{}, ev)
}

// Event returns the event stored by SetEvent.
func Event(c fiber.Ctx) (ClerkEvent, bool) {
	ev, ok := c.Locals(eventKey{}).(ClerkEvent)
	return ev, ok
}
