local ws, err = http.websocket("ws://%%HOST%%")
if err then
	error(err, 0)
	return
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

on("redraw", function(d)
	for i = 1, 16 do
		term.setPaletteColor(2 ^ (i - 1), d.P[i].R / 255, d.P[i].G / 255, d.P[i].B / 255)
	end
	for i = 1, #d.C, 2 do
		local row = d.C[i]
		local row2 = d.C[i + 1]
		local rtext, rbg, rfg = "", "", ""
		for i = 1, #row do
			rtext = rtext .. "\x87"
			rfg = rfg .. blitmap[row[i]]
			rbg = rbg .. blitmap[row2[i]]
		end
		term.setCursorPos(1, i / 2)
		term.blit(rtext, rfg, rbg)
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
	ws.send(textutils.serializeJSON({
		t = "resize", w = w, h = h
	}))
	os.pullEvent("term_resize")
end)

parallel.waitForAny(table.unpack(threads))
