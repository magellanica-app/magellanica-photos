-- Run by "make lightroom-test".
local here = arg[0]:match '^(.*)/' or '.'
package.path = here .. '/?.lua;' .. here .. '/../Magellanica.lrplugin/?.lua'
local SDK = require 'sdk'
local json = require 'json'
local Apply, Paths, Server, Store, Sync = require 'Apply', require 'Paths', require 'Server', require 'Store', require 'Sync'

local failures, current = 0, ''
local function check(what, got, want)
	if got ~= want then
		failures = failures + 1
		print(string.format('FAIL %s: %s = %q, want %q', current, what, tostring(got), tostring(want)))
	end
end
local function has(what, text, part)
	check(what .. ' has "' .. part .. '"', (text or ''):find(part, 1, true) ~= nil, true)
end

local ACCOUNT, server = 'account-1', nil

local function edit(id, path, fields)
	local result = { id = id, folder = 1, path = path, add = {}, remove = {}, deleted = false }
	for k, v in pairs(fields or {}) do result[k] = v end
	return result
end

-- A server with edits by number: { number, edit }. It answers page by page, server.size a page.
local function answer(method, url, headers, body)
	check('token', headers[1].value, 'Bearer secret')
	if method == 'PUT' then
		server.reported = json.decode(body)
		return nil, { status = 204 } -- there may be no body
	end
	local after = tonumber(url:match 'after=(%d+)')
	local only
	if url:find 'photos=' then
		only = {}
		for id in url:match('photos=([%d,]+)'):gmatch '%d+' do only[tonumber(id)] = true end
	end
	local page = { account = server.account, reset = after > server.highest, last = after, more = false, folders = server.folders, photos = {} }
	if page.reset then page.last = 0 end
	for _, row in ipairs(page.reset and {} or server.edits) do
		if row[1] > after and (not only or only[row[2].id]) then
			if #page.photos == server.size then page.more = true break end
			page.photos[#page.photos + 1] = row[2]
			page.last = row[1]
		end
	end
	return json.encode(page), { status = 200 }
end

local function start(name)
	current = name
	SDK.messages, SDK.bezels, SDK.confirms, SDK.requests, SDK.confirm, SDK.status = {}, {}, {}, {}, 'ok', 'executed'
	SDK.password = 'secret'
	SDK.prefs = { address = 'https://nas:10304', serverKey = '', folders = { [ACCOUNT] = { ['1'] = '/photos' } } }
	SDK.active = SDK.catalog()
	SDK.answer = answer
	server = { account = ACCOUNT, highest = 100, size = 1000, folders = { { id = 1, path = 'lightroom' } }, edits = {} }
	return SDK.active
end
local function state() return Store.state(SDK.active) end

do
	local catalog = start 'the first run and the next ones'
	local sea, old = SDK.keyword 'Sea', SDK.keyword 'OLD'
	catalog.keywords = { sea, old }
	local a, b = catalog:add('/photos/2026/a.CR3', { old }), catalog:add('/photos/b.jpg', { sea }, ' Was\r\nhere\t ')
	server.edits = {
		{ 5, edit(1, '2026/a.CR3', { add = { 'sea', 'New' }, remove = { 'old' } }) },
		{ 6, edit(2, 'b.jpg', { add = { 'new', 'SEA' }, description = { before = 'Was\nhere', after = 'Now' } }) },
	}
	SDK.confirm = 'cancel'
	Sync.run(false)
	check('confirms', #SDK.confirms, 1)
	has('confirm', SDK.confirms[1], '2026/a.CR3: +sea, +New, -old')
	check('not now', a:names(), 'OLD')
	check('nothing kept', state().account, nil)
	SDK.confirm = 'ok'
	Sync.run(false)
	check('a', a:names(), 'New,Sea')
	check('b', b:names(), 'New,Sea')
	check('caption', b.caption, 'Now')
	check('keywords of the catalog', #catalog.keywords, 3)
	check('last', state().last, 6)
	check('reported', server.reported.last, 6)
	check('name', server.reported.name, 'Main')
	check('id', #state().id, 36)
	check('bezel', SDK.bezels[1], 'Magellanica: Edits of 2 photos applied.')
	check('messages', #SDK.messages, 0)
	server.edits[3] = { 7, edit(1, '2026/a.CR3', { remove = { 'NEW' } }) }
	Sync.run(false)
	check('asked again', #SDK.confirms, 2)
	check('a later', a:names(), 'Sea')
	check('b later', b:names(), 'New,Sea')
	Sync.run(true)
	has('message', SDK.messages[1].title, 'No new edits')
end

do
	local catalog = start 'page by page'
	server.size = 1
	local photo = catalog:add '/photos/a.jpg'
	for i = 1, 5 do server.edits[i] = { i, edit(1, 'a.jpg', { add = { 'k' .. i } }) } end
	Sync.run(false)
	check('keywords', photo:names(), 'k1,k2,k3,k4,k5')
	check('last', state().last, 5)
end

do
	local catalog = start 'what cannot be applied does not hold up the rest'
	local a, b = catalog:add('/photos/a.jpg', {}, 'Lightroom'), catalog:add '/photos/b.jpg'
	server.edits = {
		{ 1, edit(1, 'a.jpg', { add = { 'one, two', 'fine' }, description = { before = '', after = 'Mine' } }) },
		{ 2, edit(2, 'b.jpg', { add = { 'one, two' } }) },
	}
	Sync.run(false)
	check('a', a:names(), 'fine')
	check('caption', a.caption, 'Lightroom')
	check('last', state().last, 2)
	has('message', SDK.messages[1].info, 'the keyword "one, two" could not be added')
	has('message', SDK.messages[1].info, 'the caption was changed in Lightroom too')
	check('style', SDK.messages[1].style, 'warning')
end

do
	local catalog = start 'a caption that is there already'
	local photo = catalog:add('/photos/a.jpg', {}, 'Same')
	server.edits = { { 1, edit(1, 'a.jpg', { description = { before = 'x', after = 'Same' } }) } }
	Sync.run(false)
	check('caption', photo.caption, 'Same')
	check('messages', #SDK.messages, 0)
end

do
	local catalog = start 'a caption cleared in Magellanica'
	local same, other = catalog:add('/photos/a.jpg', {}, 'Was'), catalog:add('/photos/b.jpg', {}, 'Lightroom')
	server.edits = {
		{ 1, edit(1, 'a.jpg', { description = { before = 'Was', after = '' } }) },
		{ 2, edit(2, 'b.jpg', { description = { before = 'Was', after = '' } }) },
	}
	Sync.run(false)
	check('cleared', same.caption, '')
	check('changed in Lightroom too', other.caption, 'Lightroom')
	check('last', state().last, 2)
	has('message', SDK.messages[1].info, 'b.jpg: the caption was changed in Lightroom too')
end

do
	local catalog = start 'keywords below others and people'
	local places, people = SDK.keyword 'Places', SDK.keyword 'People'
	local rome = SDK.keyword('Rome', places)
	SDK.keyword('Anna', people, 'person')
	SDK.keyword('Twice', places)
	SDK.keyword('Twice', people)
	catalog.keywords = { places, people }
	local photo = catalog:add '/photos/a.jpg'
	server.edits = { { 1, edit(1, 'a.jpg', { add = { 'rome', 'Anna', 'Twice' } }) } }
	Sync.run(false)
	check('keywords', photo:names(), 'Anna,Rome,Twice')
	check('the one below is used', photo.keywords[1], rome)
	check('new ones at the top', #catalog.keywords, 4)
end

do
	local catalog = start 'deleted photos are only marked'
	local photo = catalog:add '/photos/a.jpg'
	server.edits = { { 1, edit(1, 'a.jpg', { deleted = true }) } }
	Sync.run(false)
	check('flag', photo.pickStatus, -1)
	check('collection', catalog.collections[Apply.DELETED].photos[photo], true)
	check('still there', #catalog.photos, 1)
	has('message', SDK.messages[1].info, 'Delete Rejected Photos')
end

do
	local catalog = start 'a photo that is found later'
	catalog:add '/photos/a.jpg'
	server.edits = { { 3, edit(1, 'a.jpg', { add = { 'x' } }) }, { 4, edit(2, 'late.jpg', { add = { 'early' } }) } }
	server.size = 1
	Sync.run(false)
	check('missed after', state().missed['2'], 3)
	check('last', state().last, 4)
	has('message', SDK.messages[1].info, 'late.jpg')
	Sync.run(false)
	check('told once', #SDK.messages, 1)
	server.edits[3] = { 9, edit(2, 'moved/late.jpg', { add = { 'later' } }) }
	server.edits[2][2].path = 'moved/late.jpg'
	local photo = catalog:add '/photos/moved/late.jpg'
	Sync.run(false)
	check('keywords', photo:names(), 'early,later')
	check('missed', next(state().missed), nil)
	check('last', state().last, 9)
end

do
	local catalog = start 'the JPEG beside a RAW'
	local raw = catalog:add '/photos/a.CR3'
	server.edits = {
		{ 1, edit(1, 'A.JPG', { add = { 'x' } }) }, { 2, edit(2, 'a.CR3', { add = { 'x' } }) },
		{ 3, edit(3, 'b.jpg', { add = { 'x' } }) },
	}
	Sync.run(false)
	check('raw', raw:names(), 'x')
	check('the JPEG', state().missed['1'], nil)
	check('another one', state().missed['3'], 0)
end

do
	local catalog = start 'names in the other Unicode form and case'
	-- й and ё apart, and as one character.
	local photo = catalog:add '/photos/\208\152\204\134ога/\208\149\204\136ж.jpg'
	server.edits = { { 1, edit(1, '\208\153ога/\208\129ж.JPG', { add = { 'x' } }) } }
	Sync.run(false)
	check('keywords', photo:names(), 'x')
	check('Korean', Paths.key '\234\176\129', Paths.key '\225\132\128\225\133\161\225\134\168')
	check('Japanese', Paths.key 'が', Paths.key 'か\227\130\153')
	check('others stay', Paths.key '/写真/α.jpg', '/写真/α.jpg')
	catalog:add '/photos/Same.jpg'
	catalog:add '/photos/SAME.jpg'
	server.edits[2] = { 2, edit(2, 'same.jpg', { add = { 'x' } }) }
	Sync.run(false)
	check('ambiguous', state().missed['2'], 1)
end

do
	local catalog = start 'folders'
	server.folders[2] = { id = 2, path = 'other' }
	server.edits = { { 1, edit(1, 'a.jpg', { folder = 2, add = { 'x' } }) } }
	local photo = catalog:add '/other/a.jpg'
	Sync.run(false)
	has('unknown', SDK.messages[1].info, 'the library folder "other"')
	check('nothing kept', state().last, 0)
	Store.saveFolders(ACCOUNT, { ['1'] = '/photos', ['2'] = false })
	Sync.run(false)
	check('left out', photo:names(), '')
	check('last', state().last, 1)
	check('not missed', next(state().missed), nil)
	Store.saveFolders(ACCOUNT, { ['1'] = '/photos', ['2'] = '/other' })
	Sync.run(false)
	check('here later', photo:names(), 'x')
end

do
	local catalog = start 'another account and a restored server'
	local photo = catalog:add '/photos/a.jpg'
	server.edits = { { 1, edit(1, 'a.jpg', { add = { 'x' } }) } }
	Sync.run(false)
	server.account, server.edits = 'account-2', { { 1, edit(1, 'a.jpg', { add = { 'y' } }) } }
	Store.saveFolders('account-2', { ['1'] = '/photos' })
	Sync.run(false)
	check('asked', #SDK.confirms, 2)
	check('from zero', photo:names(), 'x,y')
	check('account', state().account, 'account-2')
	check('the other folders stay', Store.folders(ACCOUNT)['1'], '/photos')
	server.edits = { { 50, edit(1, 'a.jpg', { add = { 'z' } }) } }
	Sync.run(false)
	server.highest, server.edits = 10, { { 2, edit(1, 'a.jpg', { add = { 'w' } }) } }
	Sync.run(false)
	check('asked after a reset', #SDK.confirms, 3)
	check('last', state().last, 2)
	check('keywords', photo:names(), 'w,x,y,z')
end

do
	local catalog = start 'a busy catalog and an error'
	local photo = catalog:add '/photos/a.jpg'
	server.edits = { { 1, edit(1, 'a.jpg', { add = { 'x' } }) } }
	SDK.status = 'aborted'
	Sync.run(false)
	has('message', SDK.messages[1].info, 'busy')
	check('not reported', server.reported, nil)
	check('last', state().last, 0)
	SDK.status = 'executed'
	local create = catalog.createCollection
	server.edits[2] = { 2, edit(1, 'a.jpg', { deleted = true }) }
	catalog.createCollection = function() error 'broken' end
	Sync.run(false)
	check('undone', photo:names() .. photo.pickStatus, '0')
	check('last', state().last, 0)
	check('not reported', server.reported, nil)
	catalog.createCollection = create
	Sync.run(false)
	check('the next time', photo:names() .. photo.pickStatus, 'x-1')
end

do
	start 'failures of the connection'
	SDK.answer = function() return nil, { error = { errorCode = 'cannotConnectToHost', name = 'No route' } } end
	Sync.run(false)
	check('silent at startup', #SDK.messages, 0)
	Sync.run(true)
	check('told from the menu', SDK.messages[1].info, 'No route')
	SDK.answer = function() return '{"error":"x"}', { status = 401 } end
	Sync.run(false)
	has('token', SDK.messages[2].info, 'does not accept the token')
	SDK.answer = function() return '<html>', { status = 200 } end
	Sync.run(true)
	has('another page', SDK.messages[3].info, 'not an answer of Magellanica')
	for _, code in ipairs { 'securityError', 'serverCertificateHasUnknownRoot', 'serverCertificateHasBadDate' } do
		SDK.command = nil
		SDK.answer = function() return nil, { error = { errorCode = code } } end
		Sync.run(false)
		has(code, SDK.messages[#SDK.messages].info, 'does not trust the certificate')
		check('curl without a key', SDK.command, nil)
	end
	SDK.password = nil
	Sync.run(false)
	check('not set up', #SDK.messages, 6)
end

current = 'settings'
check('address', Server.address ' https://192.168.1.10:10304/ ', 'https://192.168.1.10:10304')
check('IPv6', Server.address 'https://[fd00::1]:10304', 'https://[fd00::1]:10304')
for _, bad in ipairs { 'http://nas', 'nas', 'https://nas/photos', 'https://nas" -k', 'https://a@b', '' } do
	check(bad, Server.address(bad), nil)
end
check('key', Server.key ' sha256//ab+/12= ', 'sha256//ab+/12=')
check('no key', Server.key '', '')
check('bad key', Server.key 'sha256//a"b', nil)
check('long', #Apply.clean(('й'):rep(2001)), 4000)
check('clean', Apply.clean '\n a\1b\r\nc\127 \n', 'a b\nc')

if failures > 0 then os.exit(1) end
print 'ok'
