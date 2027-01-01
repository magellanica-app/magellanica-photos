-- Applies edits of keywords and captions to the catalog. It never reads metadata from files, never
-- touches develop settings and deletes nothing: a photo deleted in Magellanica is only marked, and
-- the user deletes it in Lightroom.
local LrStringUtils = import 'LrStringUtils'
local LrTasks = import 'LrTasks'

local Apply = {}

Apply.DELETED = 'Deleted in Magellanica' -- the collection

local lower = LrStringUtils.lower
local LONGEST = 2000 -- characters of a description in Magellanica

-- A caption as Magellanica keeps descriptions, to compare the two: see clean_description there.
function Apply.clean(text)
	text = (text or ''):gsub('\r\n', '\n'):gsub('[\1-\9\11-\31\127]', ' ')
	text = text:gsub('^[ \n]+', ''):gsub('[ \n]+$', '')
	local count, position = 0, 1
	while position <= #text do
		count = count + 1
		if count > LONGEST then return text:sub(1, position - 1) end
		local byte = text:byte(position)
		position = position + (byte >= 240 and 4 or byte >= 224 and 3 or byte >= 192 and 2 or 1)
	end
	return text
end

-- The keywords of the catalog by name, without regard to case. One at the top is preferred; among
-- those below others only the sole one of its name is used. People are another kind of keyword.
local function keywordsByName(catalog)
	local top, below = {}, {}
	local function walk(keywords, names)
		for _, keyword in ipairs(keywords) do
			local attributes = keyword:getAttributes() or {}
			if attributes.keywordType ~= 'person' then
				local name = lower(keyword:getName())
				names[name] = names[name] == nil and keyword or names == top and names[name] or false
			end
			walk(keyword:getChildren() or {}, below)
		end
	end
	walk(catalog:getKeywords(), top)
	for name, keyword in pairs(below) do
		if keyword and not top[name] then top[name] = keyword end
	end
	return top
end

-- Reads what the photos have now, before anything is written. A job is { edit, photo }.
function Apply.prepare(catalog, jobs)
	local context = { catalog = catalog, keywords = {} }
	for _, job in ipairs(jobs) do
		job.keywords = {}
		for _, keyword in ipairs(job.photo:getRawMetadata('keywords') or {}) do
			local name = lower(keyword:getName())
			job.keywords[name] = job.keywords[name] or {}
			table.insert(job.keywords[name], keyword)
		end
		job.caption = Apply.clean(job.photo:getFormattedMetadata('caption'))
		if #job.edit.add > 0 and not context.read then
			context.keywords, context.read = keywordsByName(catalog), true
		end
	end
	return context
end

-- Applies the edits with write access to the catalog. One that cannot be applied is told in
-- problems and left out: an error here would undo all others, at every start again.
function Apply.write(context, jobs)
	local changed, problems, deleted = 0, {}, {}
	for index, job in ipairs(jobs) do
		local photo, edit, touched = job.photo, job.edit, false
		local function try(what, action)
			local ok, message = LrTasks.pcall(action)
			if ok then
				touched = true
			else
				problems[#problems + 1] = edit.path .. ': ' .. what .. ' (' .. tostring(message) .. ')'
			end
		end
		for _, name in ipairs(edit.add) do
			if not job.keywords[lower(name)] then
				try('the keyword "' .. name .. '" could not be added', function()
					local keyword = context.keywords[lower(name)]
					if not keyword then
						-- Kept for the other photos: it cannot be looked up before the write access ends.
						keyword = context.catalog:createKeyword(name, {}, true, nil, true)
						if not keyword then error('Lightroom does not take this name', 0) end
						context.keywords[lower(name)] = keyword
					end
					photo:addKeyword(keyword)
				end)
			end
		end
		for _, name in ipairs(edit.remove) do
			for _, keyword in ipairs(job.keywords[lower(name)] or {}) do
				try('the keyword "' .. name .. '" could not be removed', function() photo:removeKeyword(keyword) end)
			end
		end
		if edit.description and job.caption ~= edit.description.after then
			if job.caption == edit.description.before then
				try('the caption could not be set', function() photo:setRawMetadata('caption', edit.description.after) end)
			else
				problems[#problems + 1] = edit.path .. ': the caption was changed in Lightroom too and is kept'
			end
		end
		if edit.deleted then
			try('the photo could not be marked as rejected', function()
				photo:setRawMetadata('pickStatus', -1)
				deleted[#deleted + 1] = photo
			end)
		end
		if touched then changed = changed + 1 end
		if index % 100 == 0 then LrTasks.yield() end
	end
	if #deleted > 0 then
		local collection = context.catalog:createCollection(Apply.DELETED, nil, true)
		if not collection then error('cannot create the collection ' .. Apply.DELETED, 0) end
		collection:addPhotos(deleted)
	end
	return { changed = changed, problems = problems, deleted = #deleted }
end

return Apply
