local ws, err = http.websocket("wss://%%HOST%%")
if err then
	ws, err = http.websocket("ws://%%HOST%%")
	if err then
		error(err, 0)
		return
	end
end

local handlers = {}
local function on(t, f)
	handlers[t] = f
end

local threads = {}
local function thread(f)
	table.insert(threads, function()
		while true do if f() then break end end
	end)
end

local blitmap = {}
for i = 0, 15 do blitmap[i] = string.format("%x", i) end

local function cdist(a, b)
	local dr, dg, db = a.R - b.R, a.G - b.G, a.B - b.B
	return dr * dr + dg * dg + db * db
end
local function texel(pal, p1, p2, p3, p4, p5, p6)
	local px = { p1, p2, p3, p4, p5, p6 }
	local cand, seen = {}, {}
	for i = 1, 6 do
		local v = px[i]
		if not seen[v] then
			seen[v] = true
			cand[#cand + 1] = v
		end
	end
	if #cand == 1 then
		return " ", cand[1], cand[1]
	end

	local bestErr = math.huge
	local bestMask, bestFg, bestBg = 0, cand[1], cand[2] or cand[1]
	for i = 1, #cand do
		local fg = cand[i]
		local fgC = pal[fg + 1]
		for j = 1, #cand do
			if i ~= j then
				local bg = cand[j]
				local bgC = pal[bg + 1]
				local mask, err = 0, 0
				for k = 1, 6 do
					local pv = pal[px[k] + 1]
					local de = cdist(pv, fgC)
					local db = cdist(pv, bgC)
					if de <= db then
						mask = mask + 2 ^ (k - 1)
						err = err + de
					else
						err = err + db
					end
				end
				if err < bestErr then
					bestErr, bestMask, bestFg, bestBg = err, mask, fg, bg
				end
			end
		end
	end

	local function hasbit(m, bit) return m % (bit * 2) >= bit end
	local charCode = 128
	local bits = { 1, 2, 4, 8, 16 }
	if hasbit(bestMask, 32) then
		for k = 1, 5 do
			if not hasbit(bestMask, bits[k]) then charCode = charCode + bits[k] end
		end
		return string.char(charCode), bestBg, bestFg
	else
		for k = 1, 5 do
			if hasbit(bestMask, bits[k]) then charCode = charCode + bits[k] end
		end
		return string.char(charCode), bestFg, bestBg
	end
end


local frozen = false

on("redraw", function(d)
	if frozen then return end

	for i = 1, #d.P do
		local c = d.P[i]
		term.setPaletteColor(2 ^ (i - 1), c.R / 255, c.G / 255, c.B / 255)
	end

	local h = #d.C
	local w = (#d.C > 0) and #d.C[1] or 0
	for cy = 1, math.floor(h / 3) do
		local row1 = d.C[cy * 3 - 2]
		local row2 = d.C[cy * 3 - 1]
		local row3 = d.C[cy * 3]
		local rtext, rfg, rbg = "", "", ""
		for cx = 1, math.floor(w / 2) do
			local x1, x2 = cx * 2 - 1, cx * 2
			local ch, fg, bg = texel(d.P,
				row1[x1], row1[x2],
				row2[x1], row2[x2],
				row3[x1], row3[x2])
			rtext = rtext .. ch
			rfg = rfg .. blitmap[fg]
			rbg = rbg .. blitmap[bg]
		end
		term.setCursorPos(1, cy)
		term.blit(rtext, rfg, rbg)
	end

	for _, text in ipairs(d.T) do
		local tx, ty, fg = text.X, text.Y, text.FG or 0
		local row = d.C[ty * 3 - 2]
		local t, fgs, bgs = "", "", ""
		for i = 1, #text.Text do
			local cx = tx + i - 1
			local bg = 0
			if row and row[cx * 2 - 1] then bg = row[cx * 2 - 1] end
			t = t .. text.Text:sub(i, i)
			fgs = fgs .. blitmap[fg]
			bgs = bgs .. blitmap[bg]
		end
		if #t > 0 then
			term.setCursorPos(tx, ty)
			term.blit(t, fgs, bgs)
		end
	end
end)

thread(function()
	local msg = ws.receive()
	if not msg then return true end
	local data = textutils.unserializeJSON(msg)
	if not data then return end
	local f = handlers[data.t]
	if f then f(data) end
end)
thread(function()
	local w, h = term.getSize()
	ws.send(textutils.serializeJSON({ t = "resize", w = w, h = h }))
	os.pullEvent("term_resize")
end)

local ctrlHeld, altHeld = false, false
local function isCtrl(k) return k == keys.leftCtrl or k == keys.rightCtrl end
local function isAlt(k) return k == keys.leftAlt or k == keys.rightAlt end

thread(function()
	local ev = { os.pullEvent() }
	local name = ev[1]
	if name == "mouse_click" then
		ws.send(textutils.serializeJSON({ t = "mouse_click", button = ev[2], x = ev[3], y = ev[4] }))
	elseif name == "mouse_up" then
		ws.send(textutils.serializeJSON({ t = "mouse_up", button = ev[2], x = ev[3], y = ev[4] }))
	elseif name == "mouse_drag" then
		ws.send(textutils.serializeJSON({ t = "mouse_drag", button = ev[2], x = ev[3], y = ev[4] }))
	elseif name == "mouse_scroll" then
		ws.send(textutils.serializeJSON({ t = "mouse_scroll", dir = ev[2], x = ev[3], y = ev[4] }))
	elseif name == "key" then
		local k = ev[2]
		if isCtrl(k) then ctrlHeld = true end
		if isAlt(k) then altHeld = true end
		if altHeld and k == keys.left then
			ws.send(textutils.serializeJSON({ t = "back" }))
			return
		elseif ctrlHeld and (k == keys.q or k == keys.w) then
			return true
		elseif ctrlHeld and k == keys.l then
			local _, h = term.getSize()
			term.setCursorPos(1, h)
			term.setBackgroundColor(colors.black)
			term.setTextColor(colors.white)
			term.clearLine()
			term.write("URL: ")
			frozen = true
			local url = read()
			frozen = false
			if url and url ~= "" then
				ws.send(textutils.serializeJSON({ t = "navigate", url = url }))
			end
			return
		end
		ws.send(textutils.serializeJSON({ t = "key", key = k, held = ev[3] }))
	elseif name == "key_up" then
		local k = ev[2]
		if isCtrl(k) then ctrlHeld = false end
		if isAlt(k) then altHeld = false end
		ws.send(textutils.serializeJSON({ t = "key_up", key = k }))
	elseif name == "char" then
		if not ctrlHeld and not altHeld then
			ws.send(textutils.serializeJSON({ t = "char", char = ev[2] }))
		end
	elseif name == "paste" then
		ws.send(textutils.serializeJSON({ t = "paste", text = ev[2] }))
	end
end)

if #arg > 0 then
	ws.send(textutils.serializeJSON({ t = "navigate", url = arg[1] }))
end

pcall(parallel.waitForAny, table.unpack(threads))

-- useless fade out because i felt fancy
local old = {}
for i = 0, 15 do
	old[i] = { term.getPaletteColor(2 ^ i) }
end
for t = 1, 10 do
	for i = 0, 15 do
		local r = old[i][1] * (1 - t / 10)
		local g = old[i][2] * (1 - t / 10)
		local b = old[i][3] * (1 - t / 10)
		r, g, b = math.max(17 / 255, r), math.max(17 / 255, g), math.max(17 / 255, b)
		term.setPaletteColor(2 ^ i, r, g, b)
	end
	sleep()
end
sleep(0.5)

for i = 0, 15 do
	term.setPaletteColor(2 ^ i, term.nativePaletteColor(2 ^ i))
end

ws.close()
term.setBackgroundColor(colors.black)
term.clear()

local logo = {
	{ "           \x9f\x8f\x8f\x8f\x8f\x8f",                                  "00777777777ffffff", "fffffffffff444444" },
	{ "\x88\x90\x97\x8f\x90\x8f\x9f\x8f\x90\x90\x90\x95\x97\x8c\x97\x8c\x95", "00ff0fff000ff0f0f", "ff00f000fff40f0f4" },
	{ "\x9f\x86\x95\x8f\x95\x95\x95\x8f\x95\x96\x96\x95\x95\x8f\x95\x8f\x95", "f0ff00ff0ffffffff", "0f00ff00f00400004" },
	{ "           \x8a\x8c\x8c\x8c\x8c\x8e",                                  "00000000000444444", "fffffffffffffffff" },
}
for i, row in ipairs(logo) do
	term.setCursorPos(3, i + 1)
	term.blit(row[1], row[2], row[3])
end
term.setCursorPos(1, #logo + 2)
term.setTextColor(colors.gray)
print("   \xA9 2026 Ruby H.")
print("   g.tizu.dev/browcc")
term.setCursorPos(1, #logo + 6)
term.setTextColor(colors.white)
