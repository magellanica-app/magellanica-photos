return {
	LrSdkVersion = 6.0,
	LrSdkMinimumVersion = 5.0,
	LrToolkitIdentifier = 'app.magellanica.lightroom',
	LrPluginName = 'Magellanica Photos',
	LrPluginInfoUrl = 'https://github.com/magellanica-app/magellanica-photos',
	LrInitPlugin = 'Init.lua',
	LrForceInitPlugin = true, -- run at startup, not when the plugin is first used
	LrLibraryMenuItems = {
		{ title = 'Get edits from Magellanica', file = 'Update.lua' },
		{ title = 'Magellanica settings...', file = 'Settings.lua' },
	},
	VERSION = { major = 0, minor = 1, revision = 0 },
}
