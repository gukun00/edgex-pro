<template>
  <div class="northbound-container">
    <div class="header-container">
      <h2 class="page-title">北向数据上报</h2>
      <a-button type="primary" @click="addDialogVisible = true">
        <template #icon><icon-plus :size="16" /></template>
        添加上行通道
      </a-button>
    </div>

    <!-- 查询和筛选区域 -->
    <div class="filter-container">
      <a-input
        v-model="searchKeyword"
        placeholder="搜索通道名称或地址"
        allow-clear
        style="width: 300px"
        @press-enter="applyFilters"
      >
        <template #prefix>
          <icon-search />
        </template>
      </a-input>
      <a-select
        v-model="protocolFilter"
        placeholder="协议类型"
        allow-clear
        style="width: 150px"
      >
        <a-option value="mqtt">MQTT</a-option>
        <a-option value="http">HTTP</a-option>
        <a-option value="opcua">OPC UA</a-option>
        <a-option value="sparkplug_b">Sparkplug B</a-option>
        <a-option value="tdengine">TDengine</a-option>
      </a-select>
      <a-button type="primary" @click="applyFilters">
        <template #icon>
          <icon-search />
        </template>
        查询
      </a-button>
      <a-button v-if="searchKeyword || protocolFilter" type="text" @click="clearFilters">
        清除筛选
      </a-button>
    </div>

    <div v-if="loading" style="display: flex; justify-content: center; padding: 120px 0">
      <a-spin :size="32" />
    </div>

    <a-empty v-else-if="hasNoChannels" style="padding: 120px 0">
      <template #image><icon-upload :size="64" style="color: #cbd5e1" /></template>
      <div style="font-size: 16px; font-weight: 500; color: #4e5969">暂无已启用的上行通道</div>
      <div style="font-size: 13px; color: #86909c; margin-top: 8px">点击右上角"添加上行通道"进行配置</div>
    </a-empty>

    <div v-else class="channels-container">
      <a-row :gutter="[16, 16]">
        <a-col v-if="filteredConfig.mqtt && filteredConfig.mqtt.length > 0" :xs="24" :sm="24" :md="12" :lg="12" :xl="8">
          <NorthboundMqtt
            :items="filteredConfig.mqtt"
            :connection-status="filteredConfig.status"
            @help="openMqttHelp"
            @settings="openMqttSettings"
            @stats="openMqttStats"
            @delete="deleteProtocol"
            @start="startChannel"
            @stop="stopChannel"
          />
        </a-col>
        <a-col v-if="filteredConfig.http && filteredConfig.http.length > 0" :xs="24" :sm="24" :md="12" :lg="12" :xl="8">
          <NorthboundHttp
            :items="filteredConfig.http"
            @settings="openHttpSettings"
            @delete="deleteProtocol"
            @start="startChannel"
            @stop="stopChannel"
          />
        </a-col>
        <a-col v-if="filteredConfig.opcua && filteredConfig.opcua.length > 0" :xs="24" :sm="24" :md="12" :lg="12" :xl="8">
          <NorthboundOpcua
            :items="filteredConfig.opcua"
            @help="openOpcuaHelp"
            @settings="openOpcuaSettings"
            @stats="openOpcuaStats"
            @delete="deleteProtocol"
            @start="startChannel"
            @stop="stopChannel"
          />
        </a-col>
        <a-col v-if="filteredConfig.sparkplug_b && filteredConfig.sparkplug_b.length > 0" :xs="24" :sm="24" :md="12" :lg="12" :xl="8">
          <NorthboundSparkplug
            :items="filteredConfig.sparkplug_b"
            :connection-status="config.status"
            @settings="openSparkplugBSettings"
            @delete="deleteProtocol"
            @start="startChannel"
            @stop="stopChannel"
          />
        </a-col>
        <a-col v-if="filteredConfig.tdengine && filteredConfig.tdengine.length > 0" :xs="24" :sm="24" :md="12" :lg="12" :xl="8">
          <NorthboundTdengine
            :items="filteredConfig.tdengine"
            @settings="openTdengineSettings"
            @delete="deleteProtocol"
            @start="startChannel"
            @stop="stopChannel"
          />
        </a-col>
      </a-row>
    </div>

    <a-modal v-model:visible="addDialogVisible" title="选择上行协议" :width="480" :footer="false" unmount-on-close>
      <a-list :bordered="false">
        <a-list-item @click="addProtocol('mqtt')" style="cursor: pointer">
          <a-list-item-meta title="MQTT 客户端" description="通用 MQTT 协议，支持自定义 Payload">
            <template #avatar><icon-cloud :size="24" style="color: #0ea5e9" /></template>
          </a-list-item-meta>
        </a-list-item>
        <a-list-item @click="addProtocol('http')" style="cursor: pointer">
          <a-list-item-meta title="HTTP 推送" description="通过 HTTP POST/PUT 推送数据到服务器">
            <template #avatar><icon-upload :size="24" style="color: #165dff" /></template>
          </a-list-item-meta>
        </a-list-item>
        <a-list-item @click="addProtocol('sparkplug_b')" style="cursor: pointer">
          <a-list-item-meta title="Sparkplug B 客户端" description="基于 MQTT 的工业物联网标准协议">
            <template #avatar><icon-swap :size="24" style="color: #00b42a" /></template>
          </a-list-item-meta>
        </a-list-item>
        <a-list-item @click="addProtocol('opcua')" style="cursor: pointer">
          <a-list-item-meta title="OPC UA 服务端" description="OPC UA Server，供 SCADA/MES 采集">
            <template #avatar><icon-storage :size="24" style="color: #722ed1" /></template>
          </a-list-item-meta>
        </a-list-item>
        <a-list-item @click="addProtocol('tdengine')" style="cursor: pointer">
          <a-list-item-meta title="TDengine 时序数据库" description="将数据上报到 TDengine 时序数据库">
            <template #avatar><icon-apps :size="24" style="color: #f97316" /></template>
          </a-list-item-meta>
        </a-list-item>
      </a-list>
    </a-modal>

    <MqttSettingsDialog
      v-model="mqttDialogVisible"
      :config="mqttEditConfig"
      :all-devices="allDevices"
      @saved="fetchConfig"
    />

    <HttpSettingsDialog
      v-model="httpDialogVisible"
      :config="httpEditConfig"
      :all-devices="allDevices"
      @saved="fetchConfig"
    />

    <OpcuaSettingsDialog
      v-model="opcuaDialogVisible"
      :config="opcuaEditConfig"
      :all-devices="allDevices"
      @saved="fetchConfig"
    />

    <SparkplugSettingsDialog
      v-model="sparkplugDialogVisible"
      :config="sparkplugEditConfig"
      :all-devices="allDevices"
      @saved="fetchConfig"
    />

    <TdengineSettingsDialog
      v-model="tdengineDialogVisible"
      :config="tdengineEditConfig"
      :all-devices="allDevices"
      @saved="fetchConfig"
    />

    <MqttHelpDialog
      v-model="mqttHelpVisible"
      :topic="mqttHelpData.topic"
      :subscribe_topic="mqttHelpData.subscribe_topic"
      :write_response_topic="mqttHelpData.write_response_topic"
      :status_topic="mqttHelpData.status_topic"
      :online_payload="mqttHelpData.online_payload"
      :offline_payload="mqttHelpData.offline_payload"
    />

    <OpcuaHelpDialog
      v-model="opcuaHelpVisible"
      :port="opcuaHelpData.port"
      :endpoint="opcuaHelpData.endpoint"
    />

    <StatsDialog
      v-model="mqttStatsVisible"
      type="mqtt"
      :item-id="mqttStatsId"
    />

    <StatsDialog
      v-model="opcuaStatsVisible"
      type="opcua"
      :item-id="opcuaStatsId"
    />
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { IconPlus, IconCloud, IconUpload, IconSwap, IconStorage, IconSearch, IconApps } from '@arco-design/web-vue/es/icon'
import { Modal } from '@arco-design/web-vue'
import { showMessage } from '@/composables/useGlobalState'
import request from '@/utils/request'

import NorthboundMqtt from '@/components/northbound/NorthboundMqtt.vue'
import NorthboundHttp from '@/components/northbound/NorthboundHttp.vue'
import NorthboundOpcua from '@/components/northbound/NorthboundOpcua.vue'
import NorthboundSparkplug from '@/components/northbound/NorthboundSparkplug.vue'
import NorthboundTdengine from '@/components/northbound/NorthboundTdengine.vue'
import MqttSettingsDialog from '@/components/northbound/MqttSettingsDialog.vue'
import HttpSettingsDialog from '@/components/northbound/HttpSettingsDialog.vue'
import OpcuaSettingsDialog from '@/components/northbound/OpcuaSettingsDialog.vue'
import SparkplugSettingsDialog from '@/components/northbound/SparkplugSettingsDialog.vue'
import TdengineSettingsDialog from '@/components/northbound/TdengineSettingsDialog.vue'
import MqttHelpDialog from '@/components/northbound/MqttHelpDialog.vue'
import OpcuaHelpDialog from '@/components/northbound/OpcuaHelpDialog.vue'
import StatsDialog from '@/components/northbound/StatsDialog.vue'

const loading = ref(false)
const config = ref({ mqtt: [], http: [], opcua: [], sparkplug_b: [], tdengine: [], status: {} })
const allDevices = ref([])

// 搜索和筛选
const searchKeyword = ref('')
const protocolFilter = ref('')

// 过滤后的通道数据
const filteredConfig = computed(() => {
  const keyword = searchKeyword.value.toLowerCase()
  const protocol = protocolFilter.value
  
  const filterItems = (items, type) => {
    if (!items || items.length === 0) return []
    
    // 如果选择了协议类型，但不是当前类型，返回空数组
    if (protocol && protocol !== type) return []
    
    // 如果没有搜索关键词，返回所有项
    if (!keyword) return items
    
    // 根据关键词过滤
    return items.filter(item => {
      const name = (item.name || '').toLowerCase()
      const broker = (item.broker || item.url || item.endpoint || '').toLowerCase()
      return name.includes(keyword) || broker.includes(keyword)
    })
  }
  
  return {
    mqtt: filterItems(config.value.mqtt, 'mqtt'),
    http: filterItems(config.value.http, 'http'),
    opcua: filterItems(config.value.opcua, 'opcua'),
    sparkplug_b: filterItems(config.value.sparkplug_b, 'sparkplug_b'),
    tdengine: filterItems(config.value.tdengine, 'tdengine'),
    status: config.value.status
  }
})

// 清除筛选
const clearFilters = () => {
  searchKeyword.value = ''
  protocolFilter.value = ''
}

// 应用筛选（由于使用计算属性，实际上是自动的，这里保留用于未来扩展）
const applyFilters = () => {
  // 计算属性会自动响应变化，这里可以添加额外的逻辑
  // console.log('应用筛选:', { keyword: searchKeyword.value, protocol: protocolFilter.value })
  fetchConfig()
}

const hasNoChannels = computed(() => {
  const c = filteredConfig.value
  return (!c.mqtt || c.mqtt.length === 0) &&
    (!c.http || c.http.length === 0) &&
    (!c.opcua || c.opcua.length === 0) &&
    (!c.sparkplug_b || c.sparkplug_b.length === 0) &&
    (!c.tdengine || c.tdengine.length === 0)
})

const addDialogVisible = ref(false)

const mqttDialogVisible = ref(false)
const httpDialogVisible = ref(false)
const opcuaDialogVisible = ref(false)
const sparkplugDialogVisible = ref(false)
const tdengineDialogVisible = ref(false)

const mqttEditConfig = ref(null)
const httpEditConfig = ref(null)
const opcuaEditConfig = ref(null)
const sparkplugEditConfig = ref(null)
const tdengineEditConfig = ref(null)

const mqttHelpVisible = ref(false)
const mqttHelpData = ref({ topic: '', subscribe_topic: '', write_response_topic: '', status_topic: '', online_payload: '', offline_payload: '' })

const opcuaHelpVisible = ref(false)
const opcuaHelpData = ref({ port: 4840, endpoint: '' })

const mqttStatsVisible = ref(false)
const mqttStatsId = ref('')

const opcuaStatsVisible = ref(false)
const opcuaStatsId = ref('')

const fetchConfig = async () => {
  loading.value = true
  try {
    const data = await request.get('/api/northbound/config')
    config.value = {
      mqtt: data.mqtt || [],
      http: data.http || [],
      opcua: data.opcua || [],
      sparkplug_b: data.sparkplug_b || [],
      tdengine: data.tdengine || [],
      status: data.status || {}
    }
  } catch (e) {
    showMessage('获取配置失败: ' + e.message, 'error')
  } finally {
    loading.value = false
  }
}

const fetchAllDevices = async () => {
  try {
    const channels = await request.get('/api/channels')
    const devices = []
    for (const ch of channels) {
      const devs = await request.get(`/api/channels/${ch.id}/devices`)
      devs.forEach(d => { d.channelName = ch.name; devices.push(d) })
    }
    allDevices.value = devices
  } catch (e) {
    console.error('Failed to fetch devices', e)
  }
}

const addProtocol = (type) => {
  addDialogVisible.value = false
  if (type === 'mqtt') openMqttSettings(null)
  else if (type === 'http') openHttpSettings(null)
  else if (type === 'sparkplug_b') openSparkplugBSettings(null)
  else if (type === 'opcua') openOpcuaSettings(null)
  else if (type === 'tdengine') openTdengineSettings(null)
}

const openMqttSettings = async (item) => {
  await fetchAllDevices()
  mqttEditConfig.value = item ? JSON.parse(JSON.stringify(item)) : null
  mqttDialogVisible.value = true
}

const openHttpSettings = async (item) => {
  await fetchAllDevices()
  httpEditConfig.value = item ? JSON.parse(JSON.stringify(item)) : null
  httpDialogVisible.value = true
}

const openOpcuaSettings = async (item) => {
  await fetchAllDevices()
  opcuaEditConfig.value = item ? JSON.parse(JSON.stringify(item)) : null
  opcuaDialogVisible.value = true
}

const openSparkplugBSettings = async (item) => {
  await fetchAllDevices()
  sparkplugEditConfig.value = item ? JSON.parse(JSON.stringify(item)) : null
  sparkplugDialogVisible.value = true
}

const openTdengineSettings = async (item) => {
  await fetchAllDevices()
  tdengineEditConfig.value = item ? JSON.parse(JSON.stringify(item)) : null
  tdengineDialogVisible.value = true
}

const openMqttHelp = (item) => {
  mqttHelpData.value = {
    topic: item.topic || '',
    subscribe_topic: item.subscribe_topic || '',
    write_response_topic: item.write_response_topic || '',
    status_topic: item.status_topic || '',
    online_payload: item.online_payload || '',
    offline_payload: item.offline_payload || ''
  }
  mqttHelpVisible.value = true
}

const openOpcuaHelp = (item) => {
  opcuaHelpData.value = { port: item.port || 4840, endpoint: item.endpoint || '' }
  opcuaHelpVisible.value = true
}

const openMqttStats = (item) => {
  mqttStatsId.value = item.id
  mqttStatsVisible.value = true
}

const openOpcuaStats = (item) => {
  opcuaStatsId.value = item.id
  opcuaStatsVisible.value = true
}

const deleteProtocol = async (type, id) => {
  Modal.confirm({
    title: '确认删除',
    content: '确定要删除该配置吗？此操作不可恢复。',
    okText: '确定',
    cancelText: '取消',
    onOk: async () => {
      try {
        await request.delete(`/api/northbound/${type}/${id}`)
        showMessage('删除成功', 'success')
        fetchConfig()
      } catch (e) {
        showMessage('删除失败: ' + e.message, 'error')
      }
    }
  })
}

const startChannel = async (item) => {
  try {
    // Determine protocol type from item or context
    const type = item.type || detectProtocolType(item)
    if (!type) {
      showMessage('无法识别协议类型', 'error')
      return
    }
    
    await request.post(`/api/northbound/${type}/${item.id}/start`)
    showMessage('通道已启动', 'success')
    fetchConfig()
  } catch (e) {
    showMessage('启动失败: ' + e.message, 'error')
  }
}

const stopChannel = async (item) => {
  try {
    // Determine protocol type from item or context
    const type = item.type || detectProtocolType(item)
    if (!type) {
      showMessage('无法识别协议类型', 'error')
      return
    }
    
    await request.post(`/api/northbound/${type}/${item.id}/stop`)
    showMessage('通道已停止', 'success')
    fetchConfig()
  } catch (e) {
    showMessage('停止失败: ' + e.message, 'error')
  }
}

// Helper function to detect protocol type from item structure
const detectProtocolType = (item) => {
  if (item.broker && item.topic) return 'mqtt'
  if (item.url && item.method) return 'http'
  if (item.port && item.endpoint) return 'opcua'
  if (item.group_id && item.node_id) return 'sparkplug_b'
  if (item.host && item.database) return 'tdengine'
  return null
}

onMounted(fetchConfig)
</script>

<style scoped>
.northbound-container {
  padding: 24px;
  min-height: calc(100vh - 56px);
  background: #f1f5f9;
}

.header-container {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}

.page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
  color: #1e293b;
}

/* 筛选区域样式 */
.filter-container {
  display: flex;
  gap: 12px;
  align-items: center;
  margin-bottom: 20px;
  padding: 16px;
  background-color: #f8fafc;
  border-radius: 6px;
  border: 1px solid #e2e8f0;
}

.channels-container {
  width: 100%;
}

.channel-item {
  width: 100%;
}
</style>
