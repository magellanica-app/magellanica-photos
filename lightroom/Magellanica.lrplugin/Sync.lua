-- Gets the edits from the server and applies them, at startup and from the menu.
local LrApplication = import 'LrApplication'
local LrDialogs = import 'LrDialogs'
local LrLogger = import 'LrLogger'
local LrPathUtils = import 'LrPathUtils'
local LrTasks = import 'LrTasks'
local Apply = require 'Apply'
local Paths = require 'Paths'
local Server = require 'Server'
local Store = require 'Store'

local Sync = {}

local TITLE = 'Magellanica'
local WAIT = { timeout = 30 }
local ASKED_AT_ONCE = 500 -- photos in one request, as the server allows
local MISSED_MOST = 5000
local SHOWN = 15 -- lines in a message

local log = LrLogger('Magellanica')
log:enable('logfile')

local running = false

local function shortened(lines)
	local shown = {}
	for i = 1, math.min(#lines, SHOWN) do shown[i] = lines[i] end
	if #lines > SHOWN then shown[#shown + 1] = '... and ' .. (#lines - SHOWN) .. ' more' end
	return table.concat(shown, '\n')
end

local function photos(count)
	return count .. (count == 1 and ' photo' or ' photos')
end

-- Stops the run with a message for the user. At startup one that needs no action is only logged.
local function stop(message, quiet)
	error({ message = message, quiet = quiet }, 0)
end

local function call(settings, method, path, body)
	local answer, failure = Server.call(settings, method, path, body)
	if answer then return answer end
	local action = failure.code == 'token' or failure.code == 'certificate' or failure.code == 'otherKey'
	stop(failure.message, not action)
end

-- All answers from a number on, each with the number it was asked with.
local function pages(settings, after, photosAsked)
	local found = {}
	repeat
		local page = call(settings, 'GET', string.format('/lightroom/edits?after=%.0f%s', after, photosAsked and '&photos=' .. photosAsked or ''))
		page.after = after
		found[#found + 1] = page
		if page.more and page.last <= after then stop('The server repeats its answer.', false) end
		after = page.last
	until not page.more or page.reset
	return found
end

-- The photos not found earlier, in groups asked for with the same number: { after, ids }.
local function missedGroups(missed)
	local byNumber, groups = {}, {}
	for id, after in pairs(missed) do
		local group = byNumber[after]
		if not group or #group.ids == ASKED_AT_ONCE then
			group = { after = after, ids = {} }
			byNumber[after] = group
			groups[#groups + 1] = group
		end
		group.ids[#group.ids + 1] = id
	end
	table.sort(groups, function(a, b) return a.after < b.after end)
	return groups
end

local function copy(values)
	local result = {}
	for k, v in pairs(values) do result[k] = v end
	return result
end

-- Keeps the newest when there are too many, and returns how many were dropped.
local function limit(missed)
	local ids = {}
	for id in pairs(missed) do ids[#ids + 1] = id end
	if #ids <= MISSED_MOST then return 0 end
	table.sort(ids, function(a, b)
		if missed[a] ~= missed[b] then return missed[a] > missed[b] end
		return tonumber(a) > tonumber(b)
	end)
	for i = MISSED_MOST + 1, #ids do missed[ids[i]] = nil end
	return #ids - MISSED_MOST
end

-- Finds the photo of every edit. What is not found stays in step.missing, without the JPEGs of
-- RAW files that were found: Lightroom keeps such a pair as one photo unless told otherwise.
local function resolve(catalog, steps, folders)
	local find, stems = Paths.finder(catalog), {}
	for _, step in ipairs(steps) do
		step.jobs, step.missing = {}, {}
		for _, edit in ipairs(step.photos) do
			local folder = folders[tostring(edit.folder)]
			if folder then
				local path = Paths.join(folder, edit.path)
				local photo = find(path)
				if photo then
					step.jobs[#step.jobs + 1] = { edit = edit, photo = photo }
					stems[Paths.stem(path)] = true
				else
					step.missing[#step.missing + 1] = { edit = edit, path = path }
				end
			end
		end
	end
	for _, step in ipairs(steps) do
		local missing = {}
		for _, miss in ipairs(step.missing) do
			local isJpeg = miss.path:lower():find('%.jpe?g$')
			if not (isJpeg and stems[Paths.stem(miss.path)]) then missing[#missing + 1] = miss.edit end
		end
		step.missing = missing
	end
end

local function summary(edit)
	local parts = {}
	for _, name in ipairs(edit.add) do parts[#parts + 1] = '+' .. name end
	for _, name in ipairs(edit.remove) do parts[#parts + 1] = '-' .. name end
	if edit.description then parts[#parts + 1] = 'caption' end
	if edit.deleted then parts[#parts + 1] = 'mark as rejected' end
	return edit.path .. ': ' .. table.concat(parts, ', ')
end

local function confirmFirst(catalog, steps)
	local lines = {}
	for _, step in ipairs(steps) do
		for _, job in ipairs(step.jobs) do lines[#lines + 1] = summary(job.edit) end
	end
	if #lines == 0 then return true end
	return LrDialogs.confirm(TITLE .. ': apply the edits of ' .. photos(#lines) .. '?',
		'Catalog: ' .. LrPathUtils.leafName(catalog:getPath()) .. '\nLater edits will be applied without asking. Develop settings are never changed.\n\n'
		.. shortened(lines), 'Apply', 'Not now') == 'ok'
end

local function write(catalog, hasJobs, action)
	local done = false
	local function run()
		action()
		done = true
	end
	local status
	if hasJobs then
		status = catalog:withWriteAccessDo('Edits from Magellanica', run, WAIT)
	else
		status = catalog:withPrivateWriteAccessDo(run, WAIT) -- nothing to undo
	end
	if not done or (status and status ~= 'executed') then
		stop('Lightroom was busy. The rest will be applied the next time.', false)
	end
end

local function sync(manual)
	local settings = Store.settings()
	if settings.address == '' or settings.token == '' then
		stop('Enter the address of the server and the token first: Library > Plug-in Extras > Magellanica settings.', true)
	end
	local catalog = LrApplication.activeCatalog()
	local state = Store.state(catalog)
	local known = state.account

	local main = pages(settings, state.last)
	local account = main[1].account
	local folders = Store.folders(account)
	local mapped = false -- a folder that was left out is here now: its earlier edits are needed
	for id in pairs(state.skipped) do mapped = mapped or folders[id] end
	local first = known ~= account
	if first or main[1].reset or mapped then
		first = first or main[1].reset
		state.last, state.missed = 0, {}
		if main[1].after ~= 0 then main = pages(settings, 0) end
	end
	state.account, state.id, state.skipped = account, state.id or Store.newId(catalog), {}
	for _, folder in ipairs(main[#main].folders) do
		local id = tostring(folder.id)
		if folders[id] == nil then
			stop('Tell the plugin where the library folder "' .. folder.path .. '" is on this computer: '
				.. 'Library > Plug-in Extras > Magellanica settings.', false)
		elseif folders[id] == false then
			state.skipped[id] = true
		end
	end

	-- First the photos missed before, with all their edits since, then what is new.
	local steps = {}
	for _, group in ipairs(missedGroups(state.missed)) do
		for _, page in ipairs(pages(settings, group.after, table.concat(group.ids, ','))) do
			steps[#steps + 1] = { photos = page.photos, after = group.after }
		end
		steps[#steps].asked = group.ids
	end
	for _, page in ipairs(main) do
		steps[#steps + 1] = { photos = page.photos, after = page.after, last = page.last }
	end
	resolve(catalog, steps, folders)
	if first and not confirmFirst(catalog, steps) then return end

	local changed, deleted, problems, missing, dropped = {}, 0, {}, {}, 0
	local stillMissed = {}
	for _, step in ipairs(steps) do
		local after = copy(state)
		after.missed = copy(state.missed)
		for _, edit in ipairs(step.missing) do
			local id = tostring(edit.id)
			stillMissed[id] = true
			if not after.missed[id] then
				after.missed[id] = step.after
				missing[#missing + 1] = edit.path
			end
		end
		for _, id in ipairs(step.asked or {}) do
			if not stillMissed[id] then after.missed[id] = nil end
		end
		dropped = dropped + limit(after.missed)
		after.last = step.last or state.last
		local context, result = Apply.prepare(catalog, step.jobs), nil
		write(catalog, #step.jobs > 0, function()
			result = Apply.write(context, step.jobs)
			Store.saveState(catalog, after)
		end)
		state = after
		if result.changed > 0 then changed[#changed + 1] = result.changed end
		deleted = deleted + result.deleted
		for _, problem in ipairs(result.problems) do problems[#problems + 1] = problem end
	end

	-- Only now: the server takes the files for the truth about edits that a catalog has applied.
	local _, failure = Server.call(settings, 'PUT', '/lightroom/catalogs/' .. state.id, {
		name = LrPathUtils.removeExtension(LrPathUtils.leafName(catalog:getPath())), last = state.last,
	})
	if failure then log:warn('report: ' .. tostring(failure.message)) end

	local total = 0
	for _, count in ipairs(changed) do total = total + count end
	log:info(string.format('applied up to %.0f: %d changed, %d problems, %d not found', state.last, total, #problems, #missing))
	for _, line in ipairs(problems) do log:warn(line) end
	local lines = {}
	if deleted > 0 then
		lines[#lines + 1] = photos(deleted) .. ' deleted in Magellanica: marked as rejected and put into the collection "'
			.. Apply.DELETED .. '". Look through it and choose Photo > Delete Rejected Photos there.\n'
	end
	if #problems > 0 then lines[#lines + 1] = 'Not applied:\n' .. shortened(problems) .. '\n' end
	if #missing > 0 then
		lines[#lines + 1] = 'Not in this catalog, the plugin will look for them again:\n' .. shortened(missing) .. '\n'
	end
	if dropped > 0 then
		lines[#lines + 1] = 'Too many photos are not in this catalog: it will not look for ' .. dropped .. ' of them again.\n'
	end
	local title = total == 0 and 'No new edits.' or 'Edits of ' .. photos(total) .. ' applied.'
	if #lines > 0 or manual then
		LrDialogs.message(TITLE .. ': ' .. title, table.concat(lines, '\n'), #problems > 0 and 'warning' or 'info')
	elseif total > 0 then
		LrDialogs.showBezel(TITLE .. ': ' .. title, 4)
	end
end

-- manual: chosen in the menu, so that everything is told.
function Sync.run(manual)
	if running then
		if manual then LrDialogs.message(TITLE, 'It is getting the edits already.', 'info') end
		return
	end
	running = true
	local ok, failure = LrTasks.pcall(sync, manual)
	running = false
	if ok then return end
	if type(failure) ~= 'table' then failure = { message = 'Something went wrong: ' .. tostring(failure) } end
	log:warn(failure.message)
	if manual or not failure.quiet then LrDialogs.message(TITLE, failure.message, 'warning') end
end

return Sync
