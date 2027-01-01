if op ~= 'machine' and op ~= 'page' and revoked() then return {'denied'} end

-- 清掉可见指针和旧授权；修订号和同批次的防重放水位保持单调。
local function withdraw(h)
    local catalog = get(h..'catalog')
    if catalog ~= '' then redis.call('UNLINK',catalog) end
    redis.call('HDEL',m,h..'catalog',h..'catalogBoot',h..'summary',h..'status',h..'grant',h..'contentKey',h..'content')
end

if op == 'register' then
    local b, key = ARGV[3], ARGV[4]
    if boot == '' then
        redis.call('ZREMRANGEBYSCORE',machines,'-inf',now-machineTTL*1000)
        if not redis.call('ZSCORE',machines,id) and redis.call('ZCARD',machines) >= machineLimit then
            return {'limited'}
        end
    end
    if boot == b then
        if get('key') ~= key then return {'denied'} end
        if get('offline') == '1' or protocol ~= ARGV[6] then return {'conflict'} end
        settle(false)
    else
        if online or get('retired:'..b) ~= '' then return {'conflict'} end
        settle(true)
        if boot ~= '' then redis.call('HSET',m,'retired:'..boot,1) end
        redis.call('HSET',m,'boot',b,'key',key,'info',ARGV[5],'protocolVersion',ARGV[6],'offline',0)
        for _,name in ipairs(harnesses) do
            local h = name..':'
            if separateGrant(h) then withdraw(h) end
            redis.call('HDEL',m,h..'generation',h..'committed',h..'digest')
            if get(h..'status') ~= '' then redis.call('HSET',m,h..'status','degraded',h..'stale',1) end
        end
    end
    local result = heartbeat()
    if boot ~= b or not online then liveChange(true) end
    return result
end

if boot == '' then
    if op == 'machine' then redis.call('ZREM',machines,id) end
    return {'missing'}
end

if op == 'machine' then
    settle(false)
    local out = {'ok',get('info'),get('seen'),tostring(online)}
    for _,name in ipairs(harnesses) do
        local h = name..':'
        local show = online and (not separateGrant(h) or catalogVisible(h))
        table.insert(out,show and get(h..'summary') or '')
        table.insert(out,show and catalogStatus(h) or '')
    end
    if not online then return out end
    for _,r in ipairs(redis.call('ZRANGE',active,0,-1)) do
        if readable(r) then table.insert(out,summary(r)) end
    end
    return out
end

if op == 'page' then
    settle(false)
    if not online then return {'conflict'} end
    local h = ARGV[3]..':'
    if get(h..'catalog') == '' then return {'missing'} end
    if get(h..'catalog') ~= KEYS[3] or not catalogVisible(h) then return {'conflict'} end
    local page = redis.call('HGET',KEYS[3],'page:'..ARGV[4])
    if not page then return {'invalid'} end
    return {'ok',page}
end

local b,key,h,rev,gen = ARGV[3],ARGV[4],ARGV[5]..':',ARGV[6],ARGV[7]
if boot ~= b or not online then return {'conflict'} end
if get('key') ~= key then return {'denied'} end
-- 注册可能经过不了解扩展工具的旧副本。在本批次第一次暂存前重置旧授权和代次。
if separateGrant(h) and op == 'stage' and get(h..'reportBoot') ~= boot then
    withdraw(h)
    redis.call('HDEL',m,h..'generation',h..'committed',h..'digest')
    redis.call('HSET',m,h..'reportBoot',boot)
end
local current = get(h..'revision')
if rev ~= (current == '' and '0' or current) then return {'conflict'} end
local stage = KEYS[3]
local part,parts,digest = tonumber(ARGV[8]),tonumber(ARGV[9]),ARGV[10]
local high = get(h..'generation')
-- 比较十进制串，避免 int64 经 Lua double 丢失精度。
if #gen < #high or (#gen == #high and gen < high) then return {'conflict'} end
if get(h..'committed') == gen then
    if get(h..'digest') ~= digest then return {'conflict'} end
    if get(h..'status') ~= 'ready' or catalogVisible(h) then
        -- 同一末页可由多个副本并发构建。仅回收败者的独立候选，保留原请求重放的已发布版本。
        if op == 'publish' and ARGV[11] == 'ready' and KEYS[4] ~= get(h..'catalog') then
            redis.call('UNLINK',KEYS[4])
        end
        return {'committed'}
    end
    -- 旧副本发布未清 stale。同代重试须从完整暂存重建，否则返回冲突要求重扫。
end

if op == 'stage' then
    if protocol ~= '2' and ARGV[16] == 'true' then return {'invalid'} end
    local preferences = protocol == '2' and m or ''
    local meta, page, size = ARGV[11], ARGV[12], tonumber(ARGV[13])
    local bytes = 0
    if high ~= gen then
        if part ~= 0 then return {'conflict'} end
        redis.call('UNLINK',stage)
        redis.call('HSET',m,h..'generation',gen)
        redis.call('HSET',stage,'meta',meta)
    else
        if redis.call('HGET',stage,'meta') ~= meta then return {'conflict'} end
        local nextPart = tonumber(redis.call('HGET',stage,'next'))
        if part < nextPart then
            if redis.call('HGET',stage,'digest:'..part) ~= digest then return {'conflict'} end
            return {'ok',tostring(nextPart),preferences}
        end
        if part ~= nextPart then return {'conflict'} end
        bytes = tonumber(redis.call('HGET',stage,'bytes'))
    end
    if bytes+size > tonumber(ARGV[14]) then return {'invalid'} end
    -- 每页定长摘要按顺序拼接；重复页已在上面返回，不重复计入。
    local content = (redis.call('HGET',stage,'content') or '')..ARGV[15]
    local catalog = get(h..'catalog')
    -- 首段指纹包含 BootID；缺页或指针不匹配时也不能复用。
    if part+1 == parts and #content == parts * #ARGV[15] and catalogStatus(h) == 'ready'
        and get(h..'contentKey') == catalog and content == get(h..'content') then
        redis.call('HSET',m,h..'committed',gen,h..'digest',digest)
        redis.call('UNLINK',stage)
        return {'committed'}
    end
    redis.call('HSET',stage,'digest:'..part,digest,'page:'..part,page,'next',part+1,'bytes',bytes+size,'content',content)
    redis.call('EXPIRE',stage,stageSeconds)
    return {'ok',tostring(part+1),preferences}
end

-- 候选版本由调用方独立构建。发布前重查暂存身份、齐套页数及索引大小。
if op ~= 'publish' or high ~= gen or part+1 ~= parts
    or redis.call('HGET',stage,'next') ~= ARGV[9]
    or redis.call('HGET',stage,'digest:'..part) ~= digest then return {'conflict'} end
local status,summary = ARGV[11],ARGV[12]
local notify = status == 'ready' or status ~= get(h..'status')
if status == 'ready' then
    if redis.call('HLEN',KEYS[4]) ~= tonumber(ARGV[13]) then return {'conflict'} end
    local old = get(h..'catalog')
    if old ~= '' then redis.call('UNLINK',old) end
    redis.call('PEXPIRE',KEYS[4],redis.call('PTTL',m))
    redis.call('HSET',m,h..'catalog',KEYS[4],h..'catalogBoot',boot,h..'summary',summary,
        h..'contentKey',KEYS[4],h..'content',redis.call('HGET',stage,'content') or '')
    redis.call('HDEL',m,h..'stale')
    -- 首次发布的随机目录键充当授权批次；普通重扫和写后更新不换批。
    if separateGrant(h) then redis.call('HSETNX',m,h..'grant',KEYS[4]) end
elseif separateGrant(h) then
    withdraw(h)
elseif get(h..'catalog') == '' then
    redis.call('HSET',m,h..'summary',summary)
end
redis.call('HSET',m,h..'status',status,h..'committed',gen,h..'digest',digest)
if separateGrant(h) then
    -- active 同时包含排队和已交付的任务，最多 16 项。撤权立即释放锁，使旧 pollId 无法续租。
    for _,r in ipairs(redis.call('ZRANGE',active,0,-1)) do
        local item = redis.call('HMGET',taskKey(r),'harness','state','workspaceId','sessionId','action','input')
        if item[1] == ARGV[5] and (not readable(r) or
            (item[2] == 'queued' and targetError(item[1],item[3],item[4],item[5],item[6]))) then
            failTask(r,'target_changed')
        end
    end
end
if notify then liveChange(false) end
redis.call('UNLINK',stage)
return {'committed'}
