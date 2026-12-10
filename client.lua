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

on("redraw", function(d)
	print(d.cols, d.rows)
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
