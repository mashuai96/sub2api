/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        // Riyue reference: ice blue accents, ink text, neutral work surfaces.
        primary: {
          50: '#eff8ff',
          100: '#dcefff',
          200: '#b9e3ff',
          300: '#83d1ff',
          400: '#43b4f7',
          500: '#168fe2',
          600: '#0875c4',
          700: '#0c5f9e',
          800: '#124e80',
          900: '#163f65',
          950: '#0a2742'
        },
        gray: {
          50: '#f6f8fb',
          100: '#edf1f6',
          200: '#dce3ec',
          300: '#c3cedc',
          400: '#8b9bb0',
          500: '#63748a',
          600: '#4d5e74',
          700: '#36475e',
          800: '#23334a',
          900: '#14243b',
          950: '#091421'
        },
        // 辅助色 - 深蓝灰
        accent: {
          50: '#f8fafc',
          100: '#f1f5f9',
          200: '#e2e8f0',
          300: '#cbd5e1',
          400: '#9cacc2',
          500: '#72849e',
          600: '#485a74',
          700: '#2b3c55',
          800: '#18273e',
          900: '#101d30',
          950: '#080f1d'
        },
        // 深色模式背景
        dark: {
          50: '#f8fafc',
          100: '#f1f5f9',
          200: '#e2e8f0',
          300: '#cbd5e1',
          400: '#9cacc2',
          500: '#72849e',
          600: '#485a74',
          700: '#2b3c55',
          800: '#18273e',
          900: '#101d30',
          950: '#080f1d'
        }
      },
      fontFamily: {
        sans: [
          'system-ui',
          '-apple-system',
          'BlinkMacSystemFont',
          'Segoe UI',
          'Roboto',
          'Helvetica Neue',
          'Arial',
          'PingFang SC',
          'Hiragino Sans GB',
          'Microsoft YaHei',
          'sans-serif'
        ],
        mono: ['ui-monospace', 'SFMono-Regular', 'Menlo', 'Monaco', 'Consolas', 'monospace']
      },
      boxShadow: {
        glass: '0 8px 32px rgba(0, 0, 0, 0.08)',
        'glass-sm': '0 4px 16px rgba(0, 0, 0, 0.06)',
        glow: '0 0 0 1px rgba(22, 143, 226, 0.16)',
        'glow-lg': '0 0 0 2px rgba(22, 143, 226, 0.20)',
        card: '0 1px 2px rgba(20, 36, 59, 0.025)',
        'card-hover': '0 2px 6px rgba(20, 36, 59, 0.06)',
        'inner-glow': 'inset 0 1px 0 rgba(255, 255, 255, 0.1)'
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(var(--tw-gradient-stops))',
        'gradient-primary': 'linear-gradient(135deg, #43b4f7 0%, #0875c4 100%)',
        'gradient-dark': 'linear-gradient(135deg, #1e293b 0%, #0f172a 100%)',
        'gradient-glass':
          'linear-gradient(135deg, rgba(255,255,255,0.1) 0%, rgba(255,255,255,0.05) 100%)',
        'mesh-gradient': 'none'
      },
      animation: {
        'fade-in': 'fadeIn 0.3s ease-out',
        'slide-up': 'slideUp 0.3s ease-out',
        'slide-down': 'slideDown 0.3s ease-out',
        'slide-in-right': 'slideInRight 0.3s ease-out',
        'scale-in': 'scaleIn 0.2s ease-out',
        'pulse-slow': 'pulse 3s cubic-bezier(0.4, 0, 0.6, 1) infinite',
        shimmer: 'shimmer 2s linear infinite',
        glow: 'glow 2s ease-in-out infinite alternate'
      },
      keyframes: {
        fadeIn: {
          '0%': { opacity: '0' },
          '100%': { opacity: '1' }
        },
        slideUp: {
          '0%': { opacity: '0', transform: 'translateY(10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideDown: {
          '0%': { opacity: '0', transform: 'translateY(-10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideInRight: {
          '0%': { opacity: '0', transform: 'translateX(20px)' },
          '100%': { opacity: '1', transform: 'translateX(0)' }
        },
        scaleIn: {
          '0%': { opacity: '0', transform: 'scale(0.95)' },
          '100%': { opacity: '1', transform: 'scale(1)' }
        },
        shimmer: {
          '0%': { backgroundPosition: '-200% 0' },
          '100%': { backgroundPosition: '200% 0' }
        },
        glow: {
          '0%': { boxShadow: '0 0 0 1px rgba(22, 143, 226, 0.16)' },
          '100%': { boxShadow: '0 0 0 2px rgba(22, 143, 226, 0.20)' }
        }
      },
      backdropBlur: {
        xs: '2px'
      },
      borderRadius: {
        xl: '0.5rem',
        '2xl': '0.5rem',
        '3xl': '0.5rem',
        '4xl': '0.5rem'
      },
      letterSpacing: {
        tighter: '0', tight: '0', normal: '0', wide: '0', wider: '0', widest: '0'
      }
    }
  },
  plugins: []
}
