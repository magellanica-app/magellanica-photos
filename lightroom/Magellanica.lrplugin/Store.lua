-- What the plugin remembers. Of this computer: the address, the token, the server's key and where
-- the library folders are. Of the catalog, and inside it, so that one restored from a backup gets
-- the later edits again: the account its numbers belong to, the last edit applied, and the photos
-- that were not found.
local LrMD5 = import 'LrMD5'
local LrPasswords = import 'LrPasswords'
local LrPrefs = import 'LrPrefs'
local json = require 'json'

local Store = {}

function Store.settings()
	local prefs = LrPrefs.prefsForPlugin()
	local ok, token = pcall(LrPasswords.retrieve, 'token')
	return { address = prefs.address or '', key = prefs.serverKey or '', token = ok and token or '' }
end

function Store.saveSettings(settings)
	local prefs = LrPrefs.prefsForPlugin()
	prefs.address, prefs.serverKey = settings.address, settings.key
	LrPasswords.store('token', settings.token)
end

-- Where the library folders of an account are on this computer: the path by the id of the folder
-- as a string, or false for one that is not here.
function Store.folders(account)
	local all = LrPrefs.prefsForPlugin().folders or {}
	local copy = {}
	for id, path in pairs(all[account] or {}) do copy[id] = path end
	return copy
end

function Store.saveFolders(account, folders)
	local prefs = LrPrefs.prefsForPlugin()
	local all = {}
	for other, paths in pairs(prefs.folders or {}) do all[other] = paths end
	all[account] = folders
	prefs.folders = all -- a change inside the table might not be saved
end

local function decoded(text)
	local ok, value = pcall(json.decode, text or '')
	return ok and type(value) == 'table' and value or {}
end

-- missed: by the id of a photo as a string, the number after which its edits are still to come.
-- skipped: the ids of the folders that were not on this computer, as the keys.
function Store.state(catalog)
	local function get(field) return catalog:getPropertyForPlugin(_PLUGIN, field) end
	return {
		account = get 'account', last = tonumber(get 'last') or 0, id = get 'catalog',
		missed = decoded(get 'missed'), skipped = decoded(get 'skipped'),
	}
end

-- Must be called with write access to the catalog.
function Store.saveState(catalog, state)
	local function set(field, value) catalog:setPropertyForPlugin(_PLUGIN, field, value) end
	set('account', state.account)
	set('last', state.last)
	set('catalog', state.id)
	set('missed', json.encode(state.missed))
	set('skipped', json.encode(state.skipped))
end

-- An id for the catalog, as the SDK documents no way to make one.
function Store.newId(catalog)
	local seed = table.concat({ catalog:getPath(), os.time(), math.random(), tostring({}) }, '|')
	local hex = LrMD5.digest(seed):lower()
	return table.concat({ hex:sub(1, 8), hex:sub(9, 12), hex:sub(13, 16), hex:sub(17, 20), hex:sub(21, 32) }, '-')
end

return Store
