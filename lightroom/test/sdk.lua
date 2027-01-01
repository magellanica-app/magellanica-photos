-- A stand-in for the parts of Lightroom's SDK that the plugin uses. As in Lightroom, what is
-- created with write access cannot be looked up until it ends, and an error undoes everything.
local SDK = { messages = {}, bezels = {}, confirms = {}, requests = {}, password = nil, prefs = {}, status = 'executed' }

-- string.lower for the letters the tests use.
local function lower(text)
	text = text:lower():gsub('\208([\144-\159])', function(c) return '\208' .. string.char(c:byte() + 32) end)
	text = text:gsub('\208([\160-\175])', function(c) return '\209' .. string.char(c:byte() - 32) end)
	return (text:gsub('\208\129', '\209\145'))
end

function SDK.keyword(name, parent, kind)
	local keyword = { name = name, children = {} }
	function keyword:getName() return self.name end
	function keyword:getChildren() return self.children end
	function keyword:getAttributes() return { keywordType = kind } end
	if parent then table.insert(parent.children, keyword) end
	return keyword
end

function SDK.catalog()
	local catalog = { photos = {}, keywords = {}, collections = {}, properties = {}, writable = false, lookups = 0 }
	local undo, pending
	local function needWrite() assert(catalog.writable, 'no write access') end
	local function change(target, key, value)
		needWrite()
		local before = target[key]
		undo[#undo + 1] = function() target[key] = before end
		target[key] = value
	end
	function catalog:add(path, keywords, caption)
		local photo = { path = path, keywords = keywords or {}, caption = caption or '', pickStatus = 0 }
		function photo:getRawMetadata(key)
			if key == 'keywords' then return { unpack(self.keywords) } end
			return self[key]
		end
		function photo:getFormattedMetadata(key) return self[key] end
		function photo:setRawMetadata(key, value)
			assert(key == 'caption' or key == 'pickStatus', 'sets ' .. key)
			change(self, key, value)
		end
		function photo:addKeyword(keyword)
			assert(keyword)
			local list = { unpack(self.keywords) }
			list[#list + 1] = keyword
			change(self, 'keywords', list)
		end
		function photo:removeKeyword(keyword)
			local list = {}
			for _, other in ipairs(self.keywords) do if other ~= keyword then list[#list + 1] = other end end
			change(self, 'keywords', list)
		end
		function photo:names()
			local names = {}
			for _, keyword in ipairs(self.keywords) do names[#names + 1] = keyword.name end
			table.sort(names)
			return table.concat(names, ',')
		end
		self.photos[#self.photos + 1] = photo
		return photo
	end
	function catalog:getPath() return '/catalogs/Main.lrcat' end
	function catalog:getAllPhotos() self.lookups = self.lookups + 1 return self.photos end
	function catalog:findPhotoByPath(path)
		for _, photo in ipairs(self.photos) do if photo.path == path then return photo end end
	end
	function catalog:batchGetRawMetadata(photos)
		local found = {}
		for _, photo in ipairs(photos) do found[photo] = { path = photo.path, isVirtualCopy = false } end
		return found
	end
	function catalog:getKeywords() return self.keywords end
	function catalog:getPropertyForPlugin(_, field) return self.properties[field] end
	function catalog:setPropertyForPlugin(_, field, value)
		assert(type(value) ~= 'table')
		change(self.properties, field, value)
	end
	function catalog:createKeyword(name)
		needWrite()
		if name:find '[,;|]' then error('invalid keyword name') end
		if pending[name] then return nil end
		for _, keyword in ipairs(self.keywords) do if keyword.name == name then return keyword end end
		pending[name] = SDK.keyword(name)
		return pending[name]
	end
	function catalog:createCollection(name)
		needWrite()
		local collection = self.collections[name] or { photos = {} }
		function collection:addPhotos(photos) for _, photo in ipairs(photos) do self.photos[photo] = true end end
		change(self.collections, name, collection)
		return collection
	end
	local function access(self, run)
		if SDK.status ~= 'executed' then return SDK.status end
		assert(not self.writable, 'recursive write access')
		self.writable, undo, pending = true, {}, {}
		local ok, message = pcall(run)
		self.writable = false
		if not ok then
			for i = #undo, 1, -1 do undo[i]() end
			error(message, 0)
		end
		for _, keyword in pairs(pending) do table.insert(self.keywords, keyword) end
		return 'executed'
	end
	function catalog:withWriteAccessDo(_, run, wait) assert(wait.timeout) return access(self, run) end
	function catalog:withPrivateWriteAccessDo(run, wait) assert(wait.timeout) return access(self, run) end
	return catalog
end

-- answer(method, url, headers, body) returns a body and an info table, as LrHttp does.
local function request(method, url, headers, body)
	SDK.requests[#SDK.requests + 1] = { method = method, url = url, headers = headers, body = body }
	return SDK.answer(method, url, headers, body)
end

local modules = {
	LrApplication = { activeCatalog = function() return SDK.active end },
	LrDialogs = {
		message = function(title, info, style) table.insert(SDK.messages, { title = title, info = info or '', style = style }) end,
		confirm = function(title, info) table.insert(SDK.confirms, title .. '\n' .. info) return SDK.confirm or 'ok' end,
		showBezel = function(text) table.insert(SDK.bezels, text) end,
	},
	LrFileUtils = {
		chooseUniqueFileName = function(path) return path end,
		exists = function(path) local f = io.open(path) if f then f:close() return 'file' end return false end,
		readFile = function(path) local f = assert(io.open(path, 'rb')) local text = f:read '*a' f:close() return text end,
		delete = function(path) return os.remove(path) end,
	},
	LrHttp = {
		get = function(url, headers) return request('GET', url, headers) end,
		post = function(url, body, headers, method) return request(method, url, headers, body) end,
	},
	LrLogger = function() return { enable = function() end, info = function() end, warn = function() end } end,
	LrMD5 = { digest = function(text)
		local sum = 7
		for i = 1, #text do sum = (sum * 31 + text:byte(i)) % 2147483647 end
		return string.format('%08x', sum):rep(4)
	end },
	LrPasswords = {
		store = function(_, value) SDK.password = value end,
		retrieve = function() return SDK.password end,
	},
	LrPathUtils = {
		child = function(path, child) return path .. '/' .. child end,
		leafName = function(path) return path:match '[^/]*$' end,
		removeExtension = function(path) return (path:gsub('%.[^./]*$', '')) end,
		getStandardFilePath = function() return os.getenv 'TMPDIR' or '/tmp' end,
	},
	LrPrefs = { prefsForPlugin = function() return SDK.prefs end },
	LrStringUtils = { lower = lower },
	LrTasks = {
		pcall = pcall, yield = function() end, sleep = function() end,
		-- LrTasks.execute gives the exit code in the upper byte on a Mac, as os.execute of Lua 5.1.
		execute = function(command) SDK.command = command return os.execute(command) end,
	},
}

function import(name) return assert(modules[name], 'no module ' .. name) end
_PLUGIN = {}

return SDK
