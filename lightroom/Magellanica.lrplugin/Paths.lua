-- Finds photos of the catalog by path. The same name can be written in Unicode in two forms, with
-- a letter and its mark together or apart, and the server and this computer may hold different
-- ones. Case does not count either, as macOS and Windows take no notice of it.
local LrPathUtils = import 'LrPathUtils'
local LrStringUtils = import 'LrStringUtils'
local decomposed = require 'Decomposed'

local Paths = {}

local CHARACTER = '[%z\1-\127\194-\244][\128-\191]*'

local function utf8(code)
	return string.char(224 + math.floor(code / 4096), 128 + math.floor(code / 64) % 64, 128 + code % 64)
end

local function decompose(character)
	local parts = decomposed[character]
	if parts then return parts end
	local a, b, c = character:byte(1, 3)
	if c and a >= 234 and a <= 237 then
		local index = (a - 224) * 4096 + (b - 128) * 64 + (c - 128) - 0xAC00
		if index >= 0 and index < 11172 then -- a Korean syllable
			local tail = index % 28
			return utf8(0x1100 + math.floor(index / 588)) .. utf8(0x1161 + math.floor(index % 588 / 28))
				.. (tail > 0 and utf8(0x11A7 + tail) or '')
		end
	end
	return character
end

-- A form of a path that is the same for every way to write it.
function Paths.key(path)
	path = LrStringUtils.lower(path):gsub('\\', '/')
	if path:find('[\128-\255]') then
		path = path:gsub(CHARACTER, decompose)
	end
	return path
end

-- The key of a path without the extension, which a RAW and its JPEG share.
function Paths.stem(path)
	return (Paths.key(path):gsub('%.[^./]*$', ''))
end

function Paths.join(folder, path)
	for part in path:gmatch('[^/]+') do
		folder = LrPathUtils.child(folder, part)
	end
	return folder
end

-- Returns a function that gives the photo at a path, or nil. All paths of the catalog are read
-- once, when a photo is not found as the path is written.
function Paths.finder(catalog)
	local index
	local function build()
		index = {}
		local photos = catalog:getAllPhotos()
		local found = catalog:batchGetRawMetadata(photos, { 'path', 'isVirtualCopy' })
		for _, photo in ipairs(photos) do
			local data = found[photo]
			if data and data.path and not data.isVirtualCopy then
				local key = Paths.key(data.path)
				-- Two files whose names differ only in case: neither is surely the one meant.
				index[key] = index[key] == nil and photo or false
			end
		end
	end
	return function(path)
		local photo = catalog:findPhotoByPath(path)
		if photo then return photo end
		if not index then build() end
		return index[Paths.key(path)] or nil
	end
end

return Paths
