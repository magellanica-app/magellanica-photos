local LrFunctionContext = import 'LrFunctionContext'
local LrTasks = import 'LrTasks'

LrFunctionContext.postAsyncTaskWithContext('Magellanica at startup', function()
	LrTasks.sleep(5) -- let Lightroom finish opening the catalog
	require('Sync').run(false)
end)
