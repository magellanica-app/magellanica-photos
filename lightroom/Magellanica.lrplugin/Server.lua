-- Talks to the server: through Lightroom's own requests, and where the system refuses the server's
-- certificate, through curl, which then accepts only the key given in the settings.
local LrFileUtils = import 'LrFileUtils'
local LrHttp = import 'LrHttp'
local LrPathUtils = import 'LrPathUtils'
local LrTasks = import 'LrTasks'
local json = require 'json'

local Server = {}

local TIMEOUT = 30
local WINDOWS = WIN_ENV == true
-- What LrHttp says of a certificate that the system does not accept.
local REFUSED = { securityError = true, serverCertificateHasUnknownRoot = true, serverCertificateHasBadDate = true }

-- The address as https://host:port, or nil: the token must not travel in the clear.
function Server.address(text)
	local address = (text or ''):match('^%s*(https://[%w%.%-:%[%]]+)/?%s*$')
	return address
end

-- The key as the server shows it, '' for none, or nil.
function Server.key(text)
	text = (text or ''):match('^%s*(.-)%s*$')
	if text == '' or text:match('^sha256//[%w+/]+=*$') then return text end
	return nil
end

local function throughLightroom(method, url, token, body)
	local headers = {
		{ field = 'Authorization', value = 'Bearer ' .. token },
		{ field = 'Content-Type', value = 'application/json' },
	}
	local answer, info
	if method == 'GET' then
		answer, info = LrHttp.get(url, headers, TIMEOUT)
	else
		answer, info = LrHttp.post(url, body, headers, method, TIMEOUT)
	end
	info = info or {}
	if info.status then return { status = info.status, body = answer or '' } end
	local failure = info.error or {}
	return nil, { code = failure.errorCode, message = failure.name or failure.errorCode or 'no answer' }
end

local function temporary(name)
	return LrFileUtils.chooseUniqueFileName(LrPathUtils.child(LrPathUtils.getStandardFilePath('temp'),
		string.format('magellanica-%d-%s', math.random(1, 1000000000), name)))
end

local function write(path, text)
	local file, message = io.open(path, 'wb')
	if not file then error('cannot write ' .. path .. ': ' .. tostring(message), 0) end
	file:write(text)
	file:close()
end

local function quoted(text)
	return '"' .. text:gsub('[\\"]', '\\%0'):gsub('\n', '\\n'):gsub('\r', '\\r') .. '"'
end

-- Everything goes to curl in a file: other programs can read a command line, and the token is
-- secret. curl stops when the server has another key, also with "insecure".
local function throughCurl(method, url, token, body, key)
	local config, answer, status = temporary('request'), temporary('answer'), temporary('status')
	local ok, result, failure = LrTasks.pcall(function()
		local lines = {
			'url = ' .. quoted(url),
			'request = ' .. quoted(method),
			'header = ' .. quoted('Authorization: Bearer ' .. token),
			'header = "Content-Type: application/json"',
			'insecure',
			'pinnedpubkey = ' .. quoted(key),
			'proto = "=https"',
			'globoff',
			'silent',
			'max-time = ' .. TIMEOUT * 2,
			'output = ' .. quoted(answer),
			'write-out = "%{http_code}"',
		}
		if body then lines[#lines + 1] = 'data-raw = ' .. quoted(body) end
		if not WINDOWS then
			write(config, '')
			LrTasks.execute('/bin/chmod 600 "' .. config .. '"')
		end
		write(config, table.concat(lines, '\n') .. '\n')
		local command = string.format('%s -q -K "%s" > "%s"', WINDOWS and 'curl.exe' or '/usr/bin/curl', config, status)
		if WINDOWS then command = '"' .. command .. '"' end
		local exit = LrTasks.execute(command)
		-- On a Mac the exit code of the program is in the upper byte.
		if exit > 255 then exit = math.floor(exit / 256) end
		if exit == 90 then
			return nil, { code = 'otherKey', message = 'The server has another key than the one in the settings. '
				.. 'If its certificate was replaced, make a new token and copy the token and the key. If not, '
				.. 'another computer may be answering in its place.' }
		elseif exit ~= 0 then
			return nil, { code = 'curl', message = 'no answer (curl ' .. exit .. ')' }
		end
		return {
			status = tonumber(LrFileUtils.readFile(status)),
			body = LrFileUtils.exists(answer) and LrFileUtils.readFile(answer) or '',
		}
	end)
	for _, path in ipairs { config, answer, status } do
		if LrFileUtils.exists(path) then LrFileUtils.delete(path) end
	end
	if not ok then return nil, { code = 'curl', message = tostring(result) } end
	return result, failure
end

-- Calls the server. Returns what it answered as a table, or nil and { code, message }; code is
-- 'token' when the server does not know the token.
function Server.call(settings, method, path, body)
	local url = settings.address .. '/api/v1' .. path
	local text = body and json.encode(body)
	local answer, failure = throughLightroom(method, url, settings.token, text)
	if not answer and REFUSED[failure.code] then
		if settings.key == '' then
			return nil, { code = 'certificate', message = 'This computer does not trust the certificate of the server. '
				.. 'Make a new token in Magellanica, in a browser that opened the server itself and not through a proxy, '
				.. 'and copy the server key shown with it into the settings of the plugin.' }
		end
		answer, failure = throughCurl(method, url, settings.token, text, settings.key)
	end
	if not answer then return nil, failure end
	if answer.status == 401 then
		return nil, { code = 'token', message = 'The server does not accept the token. It may have been revoked: make a new one in your profile.' }
	elseif answer.status == 204 then
		return {}
	elseif answer.status ~= 200 then
		return nil, { code = 'status', message = 'The server answered ' .. tostring(answer.status) .. '.' }
	end
	local ok, data = pcall(json.decode, answer.body)
	if not ok or type(data) ~= 'table' then
		return nil, { code = 'answer', message = 'This is not an answer of Magellanica. Check the address.' }
	end
	return data
end

return Server
