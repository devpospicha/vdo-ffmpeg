<template>
  <div class="login">
    <!-- <starBackground></starBackground> -->
    <el-form ref="loginRef" :model="loginForm" :rules="loginRules" class="login-form" style="margin-top: -100px !important; background: #00000042">
      <h3 class="title">{{ defaultSettings.title }}</h3>

      <LangSelect title="Multilingual settings" class="langSet" />
      <el-form-item prop="username">
        <el-input v-model="loginForm.username" type="text" size="default" auto-complete="off" :placeholder="$t('login.account')">
          <template #prefix>
            <svg-icon name="user" class="el-input__icon input-icon" />
          </template>
        </el-input>
      </el-form-item>
      <el-form-item prop="password">
        <el-input
          v-model="loginForm.password"
          type="password"
          size="default"
          auto-complete="off"
          :placeholder="$t('login.password')"
          @keyup.enter="handleLogin">
          <template #prefix>
            <svg-icon name="password" class="el-input__icon input-icon" />
          </template>
        </el-input>
      </el-form-item>
      <el-form-item style="width: 100%">
        <el-button :loading="loading" size="default" type="primary" style="width: 100%" @click.prevent="handleLogin">
          <span v-if="!loading">{{ $t('login.btnLogin') }}</span>
          <span v-else>logging in...</span>
        </el-button>
      </el-form-item>
    </el-form>

    <!--  bottom  -->
    <div class="el-login-footer">
      <div v-html="defaultSettings.copyright"></div>
    </div>
  </div>
</template>

<script setup name="login">
import Cookies from 'js-cookie'
import { encrypt, decrypt } from '@/utils/jsencrypt'
import defaultSettings from '@/settings'
import starBackground from '@/views/components/starBackground.vue'
import LangSelect from '@/components/LangSelect/index.vue'
import useUserStore from '@/store/modules/user'

const userStore = useUserStore()
const router = useRouter()
const route = useRoute()
const { proxy } = getCurrentInstance()

const loginForm = ref({
  username: '',
  password: '',
  rememberMe: false,
  code: '',
  uuid: ''
})
const host = window.location.host
const loginRules = {
  username: [{ required: true, trigger: 'blur', message: ' Enter usernmae' }],
  password: [{ required: true, trigger: 'blur', message: 'Enter password' }],
  code: [{ required: true, trigger: 'change', message: 'Enter code' }]
}

const codeUrl = ref('')
const loading = ref(false)
const captchaOnOff = ref('')
const register = ref(false)
const redirect = ref()
redirect.value = route.query.redirect

function handleLogin() {
  proxy.$refs.loginRef.validate((valid) => {
    if (valid) {
      loading.value = true
      // cookie
      if (loginForm.value.rememberMe) {
        Cookies.set('username', loginForm.value.username, { expires: 30, path: host })
        Cookies.set('password', encrypt(loginForm.value.password), { expires: 30, path: host })
        Cookies.set('rememberMe', loginForm.value.rememberMe, { expires: 30, path: host })
      } else {
        // remove cookie
        Cookies.remove('username')
        Cookies.remove('password')
        Cookies.remove('rememberMe')
      }
      // action
      userStore
        .login(loginForm.value)
        .then((data) => {
          proxy.$modal.msgSuccess(proxy.$t('login.loginSuccess'))
          router.push({ path: redirect.value || '/' })
        })
        .catch((error) => {
          console.error(error)
          proxy.$modal.msgError(error.msg)
          loading.value = false
        })
    }
  })
}

function getCookie() {
  const username = Cookies.get('username')
  const password = Cookies.get('password')
  const rememberMe = Cookies.get('rememberMe')
  loginForm.value = {
    username: username === undefined ? loginForm.value.username : username,
    password: password === undefined ? loginForm.value.password : decrypt(password),
    rememberMe: rememberMe === undefined ? false : Boolean(rememberMe)
  }
}
function onAuth(type) {
  userStore.setAuthSource(type)

  switch (type) {
    default:
      window.location.href = import.meta.env.VITE_APP_BASE_API + '/auth/Authorization?authSource=' + type
      break
  }
}

getCookie()
</script>

<style lang="scss" scoped>
@import '@/assets/styles/login.scss';
.login-icon {
  width: 30px;
  margin-right: 10px;
  cursor: pointer;
}
.other-login {
  padding: 0px 10px 5px;
}
.title {
  color: white !important;
}
</style>
