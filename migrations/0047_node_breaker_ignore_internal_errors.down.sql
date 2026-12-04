-- 0047_node_breaker_ignore_internal_errors.down.sql
--
-- Откат §119.4.
--
-- ПОТЕРЯ ДАННЫХ: удаляется флаг узлов «Не считать ответ 500 отказом защиты».
-- После возврата на прежнюю версию кода ответ 500 снова открывает защиту —
-- ровно поведение до §119. При повторном накате флаг придётся включить заново
-- на тех же узлах (публикации 1С команды mcp). rollback_info.py пометит потерю
-- сам (DROP COLUMN).

ALTER TABLE nodes DROP COLUMN IF EXISTS breaker_ignore_internal_errors;
