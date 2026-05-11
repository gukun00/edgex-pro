<template>
  <a-modal v-model:visible="visible" title="TDengine 上报通道配置" :width="800" @before-ok="saveSettings" :ok-loading="loading"
    :footer="true" :mask-closable="false">
    <a-form :model="form" :content-flex="false" :merge-props="false" auto-label-width>
      <a-row>
        <a-col :span="24">
          <a-form-item label="通道名称" required>
            <a-input v-model="form.name" placeholder="例如: 生产环境 TDengine" />
          </a-form-item>
        </a-col>
      </a-row>

      <a-row :gutter="8">
        <a-col :span="24">
          <a-form-item label="启用状态">
            <a-switch v-model="form.enable" type="round" />
          </a-form-item>
        </a-col>
      </a-row>

      <a-divider orientation="left">数据库配置</a-divider>
      
      <a-alert type="info" style="margin-bottom: 16px">
        <template #icon><icon-info-circle /></template>
        TDengine 采用 WebSocket 方式进行连接，请确保服务器已启用 WebSocket 支持（默认端口 6041）
      </a-alert>
      
      <a-row :gutter="8">
        <a-col :span="24">
          <a-form-item label="服务器地址" required>
            <a-input v-model="form.host" placeholder="localhost" class="mono-text" />
          </a-form-item>
        </a-col>
      </a-row>
      <a-row :gutter="8">
        <a-col :span="12">
          <a-form-item label="WebSocket 端口">
            <a-input-number v-model="form.port" :min="1" :max="65535" placeholder="6041">
              <template #suffix>
                <span style="color: #86909c; font-size: 12px">1-65535</span>
              </template>
            </a-input-number>
          </a-form-item>
        </a-col>
        <a-col :span="12">
          <a-form-item label="数据库" required>
            <a-input v-model="form.database" placeholder="edge_data" />
          </a-form-item>
        </a-col>
      </a-row>

      <a-divider orientation="left">认证信息</a-divider>

      <a-row :gutter="8">
        <a-col :span="12">
          <a-form-item label="用户名" required>
            <a-input v-model="form.user" placeholder="root" />
          </a-form-item>
        </a-col>
        <a-col :span="12">
          <a-form-item label="密码" required>
            <a-input-password v-model="form.password" placeholder="请输入密码" />
          </a-form-item>
        </a-col>
      </a-row>

      <a-divider orientation="left">数据表配置</a-divider>

      <a-form-item label="超级表名称">
        <a-input v-model="form.super_table" placeholder="device_metrics" class="mono-text" />
      </a-form-item>

      <a-divider orientation="left">设备选择</a-divider>

      <a-form-item label="绑定设备">
        <a-select v-model="form.device_ids" multiple placeholder="选择要上报的设备" allow-search allow-clear :max-tag-count="3">
          <a-option v-for="device in allDevices" :key="device.id" :value="device.id">
            {{ device.name }} ({{ device.id }})
          </a-option>
        </a-select>
      </a-form-item>

      <a-divider orientation="left">高级配置</a-divider>

      <a-row :gutter="8">
        <a-col :span="12">
          <a-form-item label="表前缀">
            <a-input v-model="form.table_prefix" placeholder="t_" />
          </a-form-item>
        </a-col>
        <a-col :span="12">
          <a-form-item label="批量大小">
            <a-input-number v-model="form.batch_size" :min="1" :max="1000" placeholder="100">
              <template #suffix>
                <span style="color: #86909c; font-size: 12px">1-1000</span>
              </template>
            </a-input-number>
          </a-form-item>
        </a-col>
      </a-row>
      
      <a-row>
        <a-col :span="12">
          <a-form-item label="刷新间隔">
            <a-input v-model="form.flush_interval" placeholder="10s" class="mono-text" />
          </a-form-item>
        </a-col>
        <a-col :span="12">
          <a-form-item label="自动建表">
            <a-switch v-model="form.auto_create_table" type="round">
              <template #checked>是</template>
              <template #unchecked>否</template>
            </a-switch>
          </a-form-item>
        </a-col>
      </a-row>
    </a-form>
  </a-modal>
</template>

<script setup>
import { ref, reactive, watch } from 'vue'
import { IconInfoCircle } from '@arco-design/web-vue/es/icon'
import request from '@/utils/request'
import { showMessage } from '@/composables/useGlobalState'

const props = defineProps({
  modelValue: Boolean,
  config: Object,
  allDevices: { type: Array, default: () => [] }
})

const emit = defineEmits(['update:modelValue', 'saved'])

const visible = ref(false)
const loading = ref(false)

const form = reactive({
  id: '',
  name: '',
  enable: true,
  host: 'localhost',
  port: 6041,
  database: 'edge_data',
  user: 'root',
  password: '',
  super_table: 'device_metrics',
  table_prefix: 't_',
  auto_create_table: true,
  device_ids: [],
  batch_size: 100,
  flush_interval: '10s'
})

watch(() => props.modelValue, (val) => {
  visible.value = val
  if (val && props.config) {
    // 编辑模式，填充现有配置
    Object.assign(form, {
      id: props.config.id || '',
      name: props.config.name || '',
      enable: props.config.enable !== false,
      host: props.config.host || 'localhost',
      port: props.config.port || 6041,
      database: props.config.database || 'edge_data',
      user: props.config.user || 'root',
      password: props.config.password || '',
      super_table: props.config.super_table || 'device_metrics',
      table_prefix: props.config.table_prefix || 't_',
      auto_create_table: props.config.auto_create_table !== false,
      device_ids: props.config.device_ids || [],
      batch_size: props.config.batch_size || 100,
      flush_interval: props.config.flush_interval || '10s'
    })
  } else if (val) {
    // 新增模式，重置表单
    resetForm()
  }
})

watch(visible, (val) => {
  emit('update:modelValue', val)
})

const resetForm = () => {
  form.id = ''
  form.name = ''
  form.enable = true
  form.host = 'localhost'
  form.port = 6041
  form.database = 'edge_data'
  form.user = 'root'
  form.password = ''
  form.super_table = 'device_metrics'
  form.table_prefix = 't_'
  form.auto_create_table = true
  form.device_ids = []
  form.batch_size = 100
  form.flush_interval = '10s'
}

const saveSettings = async (done) => {
  // 验证必填字段
  if (!form.name) {
    showMessage('请输入通道名称', 'error')
    done(false)
    return
  }
  if (!form.host) {
    showMessage('请输入服务器地址', 'error')
    done(false)
    return
  }
  if (!form.database) {
    showMessage('请输入数据库名称', 'error')
    done(false)
    return
  }
  if (!form.user) {
    showMessage('请输入用户名', 'error')
    done(false)
    return
  }
  if (!form.password) {
    showMessage('请输入密码', 'error')
    done(false)
    return
  }

  // 验证数值范围
  if (form.port && (form.port < 1 || form.port > 65535)) {
    showMessage('WebSocket 端口必须在 1-65535 范围内', 'error')
    done(false)
    return
  }
  if (form.batch_size && (form.batch_size < 1 || form.batch_size > 1000)) {
    showMessage('批量大小必须在 1-1000 范围内', 'error')
    done(false)
    return
  }

  loading.value = true
  try {
    const payload = { ...form }

    if (form.id) {
      // 更新
      await request.put(`/api/northbound/tdengine/${form.id}`, payload)
      showMessage('TDengine 配置更新成功', 'success')
    } else {
      // 新增
      await request.post('/api/northbound/tdengine', payload)
      showMessage('TDengine 配置添加成功', 'success')
    }

    emit('saved')
    done() // 成功时关闭对话框
  } catch (e) {
    showMessage(e.message || '保存失败', 'error')
    done(false) // 失败时保持对话框打开
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.industrial-form :deep(.arco-form-item-label) {
  font-weight: 500;
}

.mono-text :deep(.arco-input) {
  font-family: 'Courier New', Courier, monospace;
}
</style>
