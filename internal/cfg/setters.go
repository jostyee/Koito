package cfg

func SetLoginGate(val bool) {
	lock.Lock()
	defer lock.Unlock()
	globalConfig.loginGate = val
}

func SetOIDCDisablePasswordLogin(val bool) {
	lock.Lock()
	defer lock.Unlock()
	globalConfig.oidcDisablePasswordLogin = val
}
