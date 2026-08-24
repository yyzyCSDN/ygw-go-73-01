基于 Go 实现的数据中心供配电与暖通监控系统项目，一款机房基础设施监控服务，完成 UPS/配电状态、精密空调、温湿度采样、告警联动与容量管理。

IDCPowerCooling 监控机房内 UPS 与配电柜状态、精密空调温湿度、冷通道温度与机柜容量。
市电失电时 UPS 接管并联动空调切换备用；机柜温度超限触发告警；容量超限拒绝新设备上线。
服务提供 Web 控制台与 JSON API，开箱即用。

## 构建

```bash
go build -mod=vendor ./...
```

## 运行

```bash
go run -mod=vendor ./cmd/idcmon -addr 127.0.0.1:8090 -dir ./data
```

启动后访问 http://127.0.0.1:8090/ 打开监控控制台。

## HTTP 接口

- `GET /api/health` 健康检查
- `GET /api/racks` 机柜容量与环境列表
- `POST /api/racks/{id}?kw=10` 修改机柜容量
- `POST /api/racks` 上架新设备
- `GET /api/devices` 设备列表
- `POST /api/devices/{id}?action=move&rack=R02` 迁移设备机柜
- `POST /api/devices/{id}?action=recover` 设备恢复
- `GET /api/power/state` 配电状态
- `POST /api/power/loss` 模拟市电失电
- `POST /api/power/restore` 模拟市电恢复
- `GET /api/cooling/units` 精密空调状态
- `POST /api/sample` 触发一轮温湿度采样与联动
- `GET /api/alarms` 告警列表
- `POST /api/alarms/{id}` 确认告警
- `POST /api/recover` 重启后告警恢复
- `GET /api/env/{rackId}` 单机柜温湿度
- `GET /api/notifications` 通知日志

## 监控机制

配电状态机：utility -> on-battery -> restoring -> utility。
空调状态机：normal -> high-temp -> degraded -> recovery。
采样链路：env 采样 -> cooling 判定 -> alarm 联动；
设备上线链路：device 注册 -> cap 容量校验。
