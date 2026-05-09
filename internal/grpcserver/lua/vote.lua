-- KEYS[1] = vote:user:{userID}     (该用户已投票主题的集合)
-- KEYS[2] = vote:count:{topic}     (计数器)
-- ARGV[1] = topic
-- 返回值：若成功新增投票则返回 1，若已投过票则返回 0
if redis.call('SISMEMBER', KEYS[1], ARGV[1]) == 1 then
  return 0
end
redis.call('SADD', KEYS[1], ARGV[1])
redis.call('INCR', KEYS[2])
return 1
