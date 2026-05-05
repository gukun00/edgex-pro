package server

import "github.com/gofiber/fiber/v2"

// scanDevice scans points in a device
func (s *Server) scanDevice(c *fiber.Ctx) error {
	// TODO: Implement ScanDevice functionality
	return c.Status(501).JSON(fiber.Map{"message": "ScanDevice not implemented yet"})
}
