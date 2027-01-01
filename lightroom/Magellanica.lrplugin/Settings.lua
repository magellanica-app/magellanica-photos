-- Asks for the address, the token and the server's key, and then where the library folders are.
local LrApplication = import 'LrApplication'
local LrBinding = import 'LrBinding'
local LrDialogs = import 'LrDialogs'
local LrFunctionContext = import 'LrFunctionContext'
local LrPathUtils = import 'LrPathUtils'
local LrView = import 'LrView'
local Paths = require 'Paths'
local Server = require 'Server'
local Store = require 'Store'

local TITLE = 'Magellanica settings'
local bind = LrView.bind

local function askServer(context)
	local f = LrView.osFactory()
	local values = LrBinding.makePropertyTable(context)
	local saved = Store.settings()
	values.address, values.token, values.key = saved.address ~= '' and saved.address or 'https://', saved.token, saved.key
	local function row(title, field)
		return f:row { f:static_text { title = title, width = LrView.share 'label', alignment = 'right' }, field }
	end
	while true do
		local answer = LrDialogs.presentModalDialog {
			title = TITLE,
			contents = f:column {
				bind_to_object = values,
				spacing = f:control_spacing(),
				row('Address of the server:', f:edit_field { value = bind 'address', width_in_chars = 45, immediate = true }),
				row('Token:', f:password_field { value = bind 'token', width_in_chars = 45, immediate = true }),
				row('Server key:', f:edit_field { value = bind 'key', width_in_chars = 45, immediate = true }),
				f:static_text {
					title = 'Make a token in Magellanica: your profile, Lightroom Classic, New token. The server key is\n'
						.. 'shown with it, and is needed when this computer does not trust the certificate of the server.',
				},
			},
			actionVerb = 'Connect',
		}
		if answer ~= 'ok' then return nil end
		local settings = {
			address = Server.address(values.address), key = Server.key(values.key),
			token = (values.token or ''):match('^%s*(.-)%s*$'),
		}
		local problem
		if not settings.address then
			problem = 'The address must be like https://192.168.1.10:10304 or https://photos.example.com, with https and without a path.'
		elseif not settings.token:match('^[%w_%-]+$') then
			problem = 'Copy the whole token from Magellanica.'
		elseif not settings.key then
			problem = 'The server key begins with sha256//. Copy it from Magellanica, or leave it empty.'
		else
			local page, failure = Server.call(settings, 'GET', '/lightroom/edits?after=0&limit=1')
			if page then
				Store.saveSettings(settings)
				return page
			end
			problem = failure.message
		end
		LrDialogs.message(TITLE, problem, 'warning')
	end
end

-- The folder of the catalog with the same name as a library folder, if there is one.
local function guess(name)
	local found
	for _, folder in ipairs(LrApplication.activeCatalog():getFolders()) do
		if Paths.key(folder:getName()) == Paths.key(LrPathUtils.leafName(name)) then
			if found then return '' end
			found = folder:getPath()
		end
	end
	return found or ''
end

local function askFolders(context, page)
	local values = LrBinding.makePropertyTable(context)
	local saved = Store.folders(page.account)
	for _, folder in ipairs(page.folders) do
		local id = tostring(folder.id)
		values['path' .. id] = saved[id] or saved[id] == nil and guess(folder.path) or ''
		values['here' .. id] = saved[id] ~= false
	end
	local function contents()
		local f = LrView.osFactory()
		local rows = {
			bind_to_object = values,
			spacing = f:control_spacing(),
			f:static_text { title = 'Where are the library folders of Magellanica on this computer?' },
		}
		for _, folder in ipairs(page.folders) do
			local path, here = 'path' .. tostring(folder.id), 'here' .. tostring(folder.id)
			rows[#rows + 1] = f:row {
				f:checkbox { title = folder.path, value = bind(here), width = LrView.share 'folder' },
				f:edit_field { value = bind(path), enabled = bind(here), width_in_chars = 45, immediate = true },
				f:push_button {
					title = 'Choose...', enabled = bind(here),
					action = function()
						local chosen = LrDialogs.runOpenPanel {
							title = folder.path, prompt = 'Choose', canChooseFiles = false, canChooseDirectories = true,
							allowsMultipleSelection = false,
						}
						if chosen and chosen[1] then values[path] = chosen[1] end
					end,
				},
			}
		end
		rows[#rows + 1] = f:static_text { title = 'Clear the box of a folder that is not on this computer.' }
		return f:column(rows)
	end
	while true do
		if LrDialogs.presentModalDialog { title = TITLE, contents = contents(), actionVerb = 'Save' } ~= 'ok' then return false end
		local folders, empty = {}, nil
		for _, folder in ipairs(page.folders) do
			local id = tostring(folder.id)
			local path = (values['path' .. id] or ''):match('^%s*(.-)[/\\%s]*$')
			if not values['here' .. id] then
				folders[id] = false
			elseif path == '' then
				empty = folder.path
			else
				folders[id] = path
			end
		end
		if not empty then
			Store.saveFolders(page.account, folders)
			return true
		end
		LrDialogs.message(TITLE, 'Choose where "' .. empty .. '" is, or clear its box.', 'warning')
	end
end

LrFunctionContext.postAsyncTaskWithContext(TITLE, function(context)
	LrDialogs.attachErrorDialogToFunctionContext(context)
	local page = askServer(context)
	if not page then return end
	if #page.folders == 0 then
		LrDialogs.message(TITLE, 'Connected. You have no library folder in Magellanica yet.', 'info')
		return
	end
	if askFolders(context, page) then require('Sync').run(true) end
end)
