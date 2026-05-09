-- KEYS[1] = vote:user:{userID}
-- KEYS[2] = vote:count:{topic}
-- ARGV[1] = topic
-- 返回值：若成功撤销投票则返回 1，若用户原本未投票则返回 0
if redis.call('SISMEMBER', KEYS[1], ARGV[1]) == 0 then
  return 0
end
redis.call('SREM', KEYS[1], ARGV[1])
redis.call('DECR', KEYS[2])
return 1
