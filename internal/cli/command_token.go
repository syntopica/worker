package cli

func (c *command) token() (int, error) {
	const synopsis = "token {add --kind {producer,node,admin},revoke} --name NAME"
	if len(c.args) > 0 {
		action := c.args[0]
		switch action {
		case "add":
			c.args = c.args[1:]
			return c.addToken()
		case "revoke":
			c.args = c.args[1:]
			return c.revokeToken()
		case "-h", "--help":
			return usageExit, c.parse(c.flags(synopsis), 0)
		}
	}
	c.flags(synopsis).Usage()
	return usageExit, errUsage
}
