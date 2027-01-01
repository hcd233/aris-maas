-- 只读观察独立于 active、queue 和任务锁。每个账号最多八个读者，可以有界地扫描租期。
local readers = prefix..'live:readers'
local changed = prefix..'live:watch:'..id
local function wake() redis.call('PUBLISH',changed,'1') end
redis.call('ZREMRANGEBYSCORE',readers,'-inf',now)
local function untilTime(suffix)
    local deadline = 0
    for _,member in ipairs(redis.call('ZRANGE',readers,0,-1)) do
        if member:sub(1,#suffix+1) == suffix..':' then
            deadline = math.max(deadline,tonumber(redis.call('ZSCORE',readers,member)))
        end
    end
    return deadline
end
local function authorized()
    return online and boot ~= '' and get('key') ~= '' and redis.call('EXISTS',prefix..'revoked:'..get('key')) == 0
end
local function allowed(h,w,s)
    if targetError(h,w,s,'history') then return false end
    local task = redis.call('GET',prefix..'lock:'..target(h,w,s))
    return not task or redis.call('HGET',taskKey(task),'action') == 'history'
end
if op == 'watch' or op == 'publish' then
    if revoked() or get('key') ~= ARGV[4] then return {'denied'} end
    if not authorized() or boot ~= ARGV[3] then return {'conflict'} end
end
if op == 'watch' then
    local out = {'ok',tostring(now)}
    local seenTargets = {}
    for _,member in ipairs(redis.call('ZRANGE',readers,0,-1)) do
        local machine,h,w,s = member:match('^([^:]+):([^:]+):([^:]+):([^:]+):')
        if machine == id then
            local suffix = target(h,w,s)
            local k = prefix..'live:data:'..suffix
            if not seenTargets[suffix] and redis.call('HGET',k,'boot') == boot and allowed(h,w,s) then
                seenTargets[suffix] = true
                table.insert(out,redis.call('HGET',k,'target'))
                table.insert(out,redis.call('HGET',k,'watch'))
                table.insert(out,tostring(math.min(seen+leaseMs,untilTime(suffix))))
                table.insert(out,redis.call('HGET',k,'seq') or '0')
            end
        end
    end
    return out
end
local h,w,s = ARGV[5],ARGV[6],ARGV[7]
local suffix = id ~= '' and target(h,w,s) or ''
local member = suffix..':'..ARGV[8]
local k = prefix..'live:data:'..suffix
if op == 'close' then
    if redis.call('ZREM',readers,member) == 1 and id ~= '' then
        local deadline = untilTime(suffix)
        if deadline == 0 then redis.call('DEL',k) else redis.call('PEXPIREAT',k,deadline) end
        wake()
    end
    return {'ok'}
end
if id ~= '' then
    if not authorized() or not allowed(h,w,s) then return {'conflict'} end
end
if op == 'open' then
    if redis.call('ZCARD',readers) >= tonumber(ARGV[10]) then return {'limited'} end
    local deadline = now+tonumber(ARGV[9])
    local prior = untilTime(suffix)
    redis.call('ZADD',readers,deadline,member)
    redis.call('PEXPIRE',readers,leaseMs)
    if id == '' then return {'ok',''} end
    if prior == 0 or redis.call('HGET',k,'boot') ~= boot then
        redis.call('DEL',k)
        redis.call('HSET',k,'boot',boot,'watch',ARGV[8],'target',ARGV[11])
    end
    redis.call('PEXPIREAT',k,math.max(prior,deadline))
    wake()
    return {'ok',redis.call('HGET',k,'watch')}
end
if op == 'read' and not redis.call('ZSCORE',readers,member) then return {'conflict'} end
if id == '' and op == 'read' then return {'ok',''} end
if redis.call('HGET',k,'boot') ~= boot or redis.call('HGET',k,'watch') ~= ARGV[9] then return {'conflict'} end
if op == 'read' then
    if redis.call('HGET',k,'seq') == ARGV[10] then return {'ok',''} end
    return {'ok',redis.call('HGET',k,'body') or ''}
end
if op ~= 'publish' or untilTime(suffix) <= now then return {'conflict'} end
local last = tonumber(redis.call('HGET',k,'seq') or '0')
local seq = tonumber(ARGV[10])
if seq < last then return {'ok',tostring(last)} end
if seq == last then
    if redis.call('HGET',k,'body') ~= ARGV[11] then return {'duplicate'} end
else
    redis.call('HSET',k,'seq',ARGV[10],'body',ARGV[11])
    redis.call('PUBLISH',prefix..'live:event:'..suffix,'1')
end
return {'ok',ARGV[10]}
