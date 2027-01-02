-- 各入口共用同一用户槽、设备和 Redis 时钟，结算与后续读写不可分割。
local machines, m = KEYS[1], KEYS[2]
local op, id = ARGV[1], ARGV[2]
local prefix = machines:match('^(.*:)machines$')
local queue, active = prefix..'queue:'..id, prefix..'active:'..id
local clock = redis.call('TIME')
local now = clock[1]*1000 + math.floor(clock[2]/1000)
local machineTTL, maxTasks = 7*86400, 16
local harnesses = {'codex:', 'pi:', 'dsh:'}

local function get(field)
    return redis.call('HGET',m,field) or ''
end
local boot = get('boot')
local protocol = get('protocolVersion')
if protocol == '' then protocol = '1' end
local seen = tonumber(get('seen')) or 0
local online = get('offline') ~= '1' and now-seen < leaseMs

-- 设备写入的每次重入均在同一脚本内复核。已开始的下线和归档清理仍可完成。
local function revoked()
    return redis.call('EXISTS',KEYS[#KEYS]) == 1
end

-- 旧副本换批清除 committed 并降级，但不写 stale。只有本批次完整发布过的目录才可降级查看。
local function catalogVisible(h)
    if get(h..'stale') == '1' or get(h..'committed') == '' then return false end
    -- 旧副本不认识 DSH，换批时不会清除它的标志，不能把上个批次的授权补记到当前批次。
    if h == 'dsh:' and (get(h..'catalogBoot') ~= boot or get(h..'status') ~= 'ready') then return false end
    local catalog = get(h..'catalog')
    if catalog == '' or redis.call('EXISTS',catalog) == 0 then return false end
    if get(h..'catalogBoot') ~= boot then
        -- 旧副本发布不记录批次，只有换批后重新提交 ready 才能补记。
        if get(h..'status') ~= 'ready' then return false end
        redis.call('HSET',m,h..'catalogBoot',boot)
    end
    return true
end

local function catalogStatus(h)
    local status = get(h..'status')
    if status == 'ready' and not catalogVisible(h) then return 'degraded' end
    return status
end

local function heartbeat()
    local ttl = machineTTL
    redis.call('HSET',m,'seen',now)
    redis.call('EXPIRE',m,ttl)
    redis.call('ZADD',machines,now,id)
    redis.call('EXPIRE',machines,ttl)
    local out = {'ok',tostring(now)}
    for _,h in ipairs(harnesses) do
        -- 旧副本会写 ready 却未清除新批次的 stale。降级一次，让周期轮询触发完整重报。
        if get(h..'status') == 'ready' and get(h..'stale') == '1' then
            redis.call('HSET',m,h..'status','degraded')
            redis.call('HINCRBY',m,h..'revision',1)
        end
        local catalog = get(h..'catalog')
        if catalog ~= '' then redis.call('EXPIRE',catalog,ttl) end
        local revision = redis.call('HGET',m,h..'revision') or '0'
        -- 固定位置留空表示协议未开放该工具，0 则表示可首次上报。
        if h == 'dsh:' and protocol ~= '2' then revision = '' end
        table.insert(out,revision)
    end
    return out
end

local function taskKey(r)
    return prefix..'task:'..r
end

local function target(h,w,s)
    return id..':'..h..':'..w..':'..s
end

-- 归档时移走整个会话索引。即使旧流尚未清空、同 ID 的原生会话重新出现，也不能再读旧正文。

local function readable(r)
    local v = redis.call('HMGET',taskKey(r),'machineId','action','harness','workspaceId','sessionId','state','revoked')
    if v[1] ~= id or v[7] then return false end
    if v[5] == '' or (v[2] == 'archive' and v[6] == 'succeeded') then return true end
    local index = prefix..'sessionTasks:'..target(v[3],v[4],v[5])
    return (tonumber(redis.call('ZSCORE',index,r)) or 0) > now
end

-- task 和 stream 到期时已无法从原键读取尺寸，另存各任务占用及到期时间。
local usage, expiry = prefix..'usage', prefix..'usageExpiry'
local function charge(r,bytes)
    if bytes == 0 then return end
    redis.call('HINCRBY',usage,r,bytes)
    redis.call('HINCRBY',usage,'total',bytes)
end

local function release(r)
    local bytes = redis.call('HGET',usage,r)
    if bytes then
        redis.call('HINCRBY',usage,'total',-tonumber(bytes))
        redis.call('HDEL',usage,r)
    end
    redis.call('ZREM',expiry,r)
end

local function supports(raw,action)
    if type(raw.capabilities) ~= 'table' then return false end
    for _,cap in ipairs(raw.capabilities) do
        if cap == action then return true end
    end
    return false
end

local function webPreference(h,w,s)
    return h..':web:'..w..':'..s
end

-- 入队和实际交付分别检查可见快照，history 仍受两级能力约束。
local function targetError(h,w,s,action,input)
    local catalog = get(h..':catalog')
    if catalogStatus(h..':') ~= 'ready' then return 'conflict' end
    local available = redis.call('HGET',catalog,'workspace:'..w)
    if not available then return 'missing' end
    local session
    if s ~= '' then
        local raw = redis.call('HGET',catalog,'session:'..s)
        if not raw then return 'missing' end
        session = cjson.decode(raw)
        if session.workspaceId ~= w then return 'missing' end
        if not supports(session,action) or (session.busy and action ~= 'history') then return 'conflict' end
    end
    if available ~= 'true' and action ~= 'history' then return 'conflict' end
    if not supports(cjson.decode(get(h..':summary')),action) then return 'conflict' end
    if action ~= 'create' and action ~= 'send' then return end
    if not input then return 'conflict' end
    local task = cjson.decode(input)
    if protocol ~= '2' and (task.modelKey or task.followNative) then return 'invalid' end
    local models = redis.call('HGET',catalog,'models')
    if models == '0' then return 'conflict' end
    if task.followNative then return end
    local key,effort = task.modelKey,task.effort
    -- 缺省只适用于首建、不支持选模的设备或已有完整设置的会话。
    if not key then
        if not session or session.followNative then return end
        -- 从未选模的设备仍可用本机默认；撤销枚举不能绕过已经确认的 Web 选择。
        if not models and (protocol ~= '2' or get(webPreference(h,w,s)) == '') then return end
        key,effort = session.modelKey,session.effort
        if not key then return 'conflict' end
    end
    local levels = redis.call('HGET',catalog,'model:'..key)
    if not levels or (effort and not levels:find(':'..effort..':',1,true)) then return 'conflict' end
    if not task.modelKey then
        if not effort and levels ~= '::' and not session.nativeEffort then return 'conflict' end
        -- 仅返回由旧格式续聊继承的选择，不能把它当成主动设置。
        return nil,key,effort
    end
end

-- 同批次内插件断连、原生归档或撤回读取权限，都不能通过旧任务取回正文。
local function canReplay(r)
    local t = taskKey(r)
    if redis.call('HGET',t,'harness') ~= 'dsh' then return true end
    local v = redis.call('HMGET',t,'boot','connection','workspaceId','sessionId','action','state','createdCatalog')
    if v[1] ~= boot or v[2] ~= get('dsh:connection') or not catalogVisible('dsh:') then return false end
    -- 新建的会话在绑定后可能尚未入册，完成时写入的临时条目要等首次重扫才有能力。
    if v[5] == 'create' and (v[4] == '' or v[6] == 'running' or v[7] == get('dsh:committed')) then
        return redis.call('HEXISTS',get('dsh:catalog'),'workspace:'..v[3]) == 1
    end
    return not targetError('dsh',v[3],v[4],'history')
end

-- 清单先切换再通知。归档后即使同一 ID 重现，也不能取回旧观察窗口。
local function liveChange(reset, changedTarget)
    local readers = prefix..'live:readers'
    local removed = false
    for _,member in ipairs(redis.call('ZRANGE',readers,0,-1)) do
        local machine,h,w,s = member:match('^([^:]+):([^:]+):([^:]+):([^:]+):')
        if machine == id then
            local suffix = target(h,w,s)
            if reset or suffix == changedTarget or targetError(h,w,s,'history') then
                redis.call('ZREM',readers,member)
                redis.call('DEL',prefix..'live:data:'..suffix)
                removed = true
            end
        end
    end
    if removed or reset then redis.call('PUBLISH',prefix..'live:watch:'..id,'1') end
    redis.call('PUBLISH',prefix..'live:catalog','1')
end

local function summary(r)
    local v = redis.call('HMGET',taskKey(r),'action','machineId','harness','workspaceId','sessionId',
        'state','lastSeq','createdAt','updatedAt','reason')
    return cjson.encode({taskId=r,action=v[1],machineId=v[2],harness=v[3],workspaceId=v[4],sessionId=v[5],
        state=v[6],lastSeq=tonumber(v[7]),createdMs=tonumber(v[8]),updatedMs=tonumber(v[9]),reason=v[10] or ''})
end

-- 活动时预留租约过期后的回放窗口。终态只释放自己持有的锁。
local function retain(r,isActive)
    local t = taskKey(r)
    local v = redis.call('HMGET',t,'action','harness','workspaceId','sessionId')
    local seconds = v[1] == 'history' and 600 or 86400
    if isActive then seconds = seconds + leaseMs/1000 end
    redis.call('EXPIRE',t,seconds)
    redis.call('EXPIRE',prefix..'events:'..r,seconds)
    if redis.call('HEXISTS',usage,r) == 1 then
        redis.call('ZADD',expiry,now+seconds*1000,r)
        redis.call('EXPIRE',usage,86400+leaseMs/1000)
        redis.call('EXPIRE',expiry,86400+leaseMs/1000)
    end
    if v[4] == '' then return end
    local suffix = target(v[2],v[3],v[4])
    local lock = prefix..'lock:'..suffix
    if redis.call('GET',lock) == r then
        if isActive then redis.call('PEXPIREAT',lock,now+leaseMs) else redis.call('DEL',lock) end
    end
    local latest = prefix..'latest:'..suffix
    if redis.call('GET',latest) == r then redis.call('EXPIRE',latest,seconds) end
    local index = prefix..'sessionTasks:'..suffix
    redis.call('ZREMRANGEBYSCORE',index,'-inf',now)
    redis.call('ZADD',index,now+seconds*1000,r)
    redis.call('EXPIRE',index,86400+leaseMs/1000)
end

local function renew(r)
    redis.call('ZADD',active,now+leaseMs,r)
    redis.call('EXPIRE',active,86400+leaseMs/1000)
    retain(r,true)
end

local function removeActive(r)
    redis.call('ZREM',active,r)
    redis.call('ZREM',queue,r)
end

local function finish(r,state,reason)
    local t = taskKey(r)
    redis.call('HSET',t,'state',state,'reason',reason or '','updatedAt',now)
    redis.call('HDEL',t,'input','boundTitle','userMessageId','inheritedModel','inheritedEffort')
    removeActive(r)
    retain(r,false)
    -- 页面重开可能在等待上一页仍占用目标的 history。释放后立即核对最新生成。
    if redis.call('HGET',t,'action') == 'history' or state ~= 'succeeded' then
        redis.call('PUBLISH',prefix..'live:catalog','1')
    end
end

local function failTask(r,reason)
    local seq = tonumber(redis.call('HGET',taskKey(r),'lastSeq'))+1
    local data = cjson.encode({taskId=r,seq=seq,type='error',reason=reason})
    redis.call('XADD',prefix..'events:'..r,seq..'-0','data',data)
    charge(r,#data)
    redis.call('HSET',taskKey(r),'lastSeq',seq)
    finish(r,reason == 'interrupted' and 'interrupted' or 'failed',reason)
end

-- active 的分数是排队或运行截止毫秒。插件单独断连时仅结算该工具的任务。
local function settle(force,harness)
    local due = redis.call('ZRANGEBYSCORE',active,'-inf',force and '+inf' or now,'WITHSCORES','LIMIT',0,maxTasks)
    for i=1,#due,2 do
        local r = due[i]
        local fields = redis.call('HMGET',taskKey(r),'machineId','state','harness')
        if harness and fields[3] ~= harness then
            -- 其他工具仍在同一台设备上运行，保留其任务和租约。
        elseif fields[1] ~= id then
            removeActive(r)
        elseif fields[2] == 'queued' then
            failTask(r,tonumber(due[i+1]) <= now and 'queue_timeout' or 'target_changed')
        elseif fields[2] == 'running' then
            failTask(r,'interrupted')
        else
            removeActive(r)
        end
    end
end
