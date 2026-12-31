import * as THREE from 'three'

// Model units follow the 780 × 710 illustration. A 3:4 overhead view foreshortens
// the ground plane, while the ball stays round.
function ground(x: number, y: number) {
  return new THREE.Vector3(x - 390, 0, (y - 355) / 0.6)
}

export const stations = [ground(180, 183), ground(557, 239), ground(527, 528)]

function lane() {
  const path = new THREE.CurvePath<THREE.Vector3>()
  let start = ground(-1000, 810)
  function segment(a: number, b: number, c: number, d: number, x: number, y: number) {
    const end = ground(x, y)
    path.add(new THREE.CubicBezierCurve3(start, ground(a, b), ground(c, d), end))
    start = end
  }
  segment(-500, 544, 100, 226, 283, 129)
  segment(455, 38, 702, 180, 505, 283)
  segment(410, 330, 313, 374, 217, 420)
  segment(56, 497, 291, 655, 462, 566)
  segment(575, 507, 1090, 245, 1780, -110)
  return path
}

const paint = (color: string) =>
  new THREE.MeshPhongMaterial({ color, shininess: 46, specular: 0x433d58 })

// Sweep a beveled channel and a soft shadow along the same centerline.
function ribbon(points: THREE.Vector3[], profile: number[][], color: string, shadow = false) {
  const positions: number[] = []
  const colors: number[] = []
  const indices: number[] = []
  const normal = new THREE.Vector3()
  const tint = new THREE.Color(color)
  const width = profile.length
  points.forEach((point, i) => {
    normal.subVectors(points[i + 1] ?? point, points[i - 1] ?? point).normalize()
    const dx = -normal.z
    const dz = normal.x
    profile.forEach(([offset = 0, height = 0, intensity = 1], j) => {
      positions.push(point.x + dx * offset, height, point.z + dz * offset)
      if (shadow) colors.push(tint.r, tint.g, tint.b, intensity)
      else colors.push(tint.r * intensity, tint.g * intensity, tint.b * intensity)
      if (!i || !j) return
      const n = i * width + j
      indices.push(n - width - 1, n - 1, n, n - width - 1, n, n - width)
    })
  })
  const geometry = new THREE.BufferGeometry()
  geometry.setAttribute('position', new THREE.Float32BufferAttribute(positions, 3))
  geometry.setAttribute('color', new THREE.Float32BufferAttribute(colors, shadow ? 4 : 3))
  geometry.setIndex(indices)
  geometry.computeVertexNormals()
  const material = shadow
    ? new THREE.MeshBasicMaterial({ transparent: true, depthWrite: false })
    : paint('#ffffff')
  material.vertexColors = true
  material.side = THREE.DoubleSide
  return new THREE.Mesh(geometry, material)
}

function track(points: THREE.Vector3[]) {
  const rails = new THREE.Group()
  const edge = [
    [-65, -35, 0.29],
    [-65, 12, 0.49],
    [-64, 15, 0.8],
    [-61, 17, 2.3],
    [-54, 17, 1.25],
    [-51, 15, 0.95],
    [-50, 12, 0.35],
    [-49, 4, 0.22],
    [-46, 1, 0.48],
    [-39, 0, 1],
  ]
  const reflected = edge.toReversed().map(([x = 0, y, t]) => [-x, y ?? 0, t ?? 1])
  rails.add(ribbon(points, [...edge, ...reflected], '#8242f5'))
  rails.add(
    ribbon(
      points,
      [
        [-128, -78, 0],
        [-94, -78, 0.06],
        [-52, -78, 0.25],
        [35, -78, 0.3],
        [85, -78, 0.11],
        [132, -78, 0],
      ],
      '#361279',
      true,
    ),
  )
  const dashes = new THREE.InstancedMesh(
    new THREE.BoxGeometry(4, 1, 16),
    paint('#d5bcff'),
    Math.floor(points.length / 4),
  )
  const matrix = new THREE.Matrix4()
  for (let i = 0; i < dashes.count; i++) {
    const point = points[i * 4]
    const next = points[i * 4 + 1]
    if (!point || !next) continue
    matrix.makeRotationY(Math.atan2(next.x - point.x, next.z - point.z))
    dashes.setMatrixAt(i, matrix.setPosition(point))
  }
  rails.add(dashes)
  return rails
}

function station(position: THREE.Vector3) {
  const base = new THREE.Group()
  base.position.copy(position)
  function disk(radius: number, bottom: number, height: number, color: string) {
    const mesh = new THREE.Mesh(
      new THREE.CylinderGeometry(radius, radius, height, 96),
      paint(color),
    )
    mesh.position.y = bottom + height / 2
    base.add(mesh)
    return mesh
  }
  function rim(radius: number, height: number, size: number, color: string) {
    const mesh = new THREE.Mesh(new THREE.TorusGeometry(radius, size, 12, 96), paint(color))
    mesh.rotation.x = Math.PI / 2
    mesh.position.y = height
    base.add(mesh)
    return mesh
  }
  disk(81, -39, 52, '#5220bc')
  disk(78, 13, 6, '#3f1299')
  rim(77, 18, 4, '#ad89ff')
  const cap = disk(64, 16, 26, '#ded8ff')
  const lip = rim(60, 42, 4, '#ffffff')
  const face = disk(60, 42, 4, '#ffffff')
  return {
    base,
    offset: 0,
    press(offset: number) {
      this.offset = offset
      cap.position.y = 29 + offset
      lip.position.y = 42 + offset
      face.position.y = 44 + offset
    },
  }
}

// A small studio reflection map keeps the chrome local to the dashboard.
function studio() {
  const canvas = document.createElement('canvas')
  canvas.width = 1024
  canvas.height = 512
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('No canvas context')
  const sky = ctx.createLinearGradient(0, 0, 0, 512)
  const bands = [
    '#ffffff',
    '#c8c7e2',
    '#efedff',
    '#151134',
    '#39335b',
    '#9885d7',
    '#f5f1ff',
    '#5941ab',
  ]
  const stops = [0, 0.22, 0.46, 0.475, 0.5, 0.69, 0.85, 1]
  bands.forEach((color, i) => sky.addColorStop(stops[i] ?? 0, color))
  ctx.fillStyle = sky
  ctx.fillRect(0, 0, 1024, 512)
  ctx.fillStyle = '#fff'
  ctx.fillRect(385, 37, 255, 83)
  ctx.fillRect(735, 159, 119, 23)
  ctx.fillStyle = '#27106c'
  ctx.fillRect(0, 382, 1024, 75)
  ctx.fillStyle = '#aa85ff'
  ctx.fillRect(0, 391, 1024, 7)
  const map = new THREE.CanvasTexture(canvas)
  map.mapping = THREE.EquirectangularReflectionMapping
  map.colorSpace = THREE.SRGBColorSpace
  return map
}

function contactShadow() {
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = 128
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('No canvas context')
  const gradient = ctx.createRadialGradient(64, 64, 0, 64, 64, 64)
  gradient.addColorStop(0, '#180542ed')
  gradient.addColorStop(0.46, '#28006176')
  gradient.addColorStop(1, '#34006700')
  ctx.fillStyle = gradient
  ctx.fillRect(0, 0, 128, 128)
  const material = new THREE.MeshBasicMaterial({
    map: new THREE.CanvasTexture(canvas),
    transparent: true,
    depthWrite: false,
  })
  const shadow = new THREE.Mesh(new THREE.PlaneGeometry(195, 195), material)
  shadow.rotation.x = -Math.PI / 2
  return shadow
}

export function createTrackModel() {
  const scene = new THREE.Scene()
  const path = lane()
  const points = path.getSpacedPoints(Math.floor(path.getLength() / 10))
  const light = new THREE.DirectionalLight(0xfffaff, 2.2)
  light.position.set(-4, 9, 3)
  const fill = new THREE.DirectionalLight(0xcccaff, 1.2)
  fill.position.set(5, 3, -4)
  scene.add(light, fill, new THREE.HemisphereLight(0xffffff, 0xb49afe, 1.55), track(points))

  const hubs = stations.map(station)
  for (const hub of hubs) {
    const shade = contactShadow()
    shade.scale.setScalar(1.45)
    shade.material.opacity = 0.35
    shade.position.copy(hub.base.position)
    shade.position.y = -74
    scene.add(hub.base, shade)
  }
  const envMap = studio()
  const sphere = new THREE.Mesh(
    new THREE.SphereGeometry(72, 64, 40),
    new THREE.MeshBasicMaterial({ envMap }),
  )
  const shade = contactShadow()
  scene.add(sphere, shade)
  const length = path.getLength()
  const center = points.findIndex((p) => p.z > 12 && p.x < 0 && p.x > -140) / (points.length - 1)
  sphere.material.envMapRotation.z = -0.52
  let start = 0
  let end = 1
  function setViewWidth(halfWidth: number) {
    const margin = halfWidth + 85
    start = points.findIndex((p) => p.x > -margin) / (points.length - 1)
    end = points.findLastIndex((p) => p.x < margin) / (points.length - 1)
  }

  function moveBall(offset: number, lap: number, jump: number) {
    // Wrap outside the viewport and lift the ball as it clears each bumper.
    const distance = center - start + offset / length + lap * (end - start)
    const point = path.getPoint(start + THREE.MathUtils.euclideanModulo(distance, end - start))
    for (const position of stations) {
      const separation = position.distanceTo(point)
      jump = Math.max(jump, 90 * Math.max(0, 1 - (separation / 190) ** 2))
    }
    sphere.material.envMapRotation.y = offset * 0.002 + lap * Math.PI * 2
    sphere.position.copy(point)
    sphere.position.y = 72 + jump
    shade.position.copy(point)
    shade.position.y = 2
    shade.material.opacity = 1 - jump / 250
    return sphere.position
  }
  function dispose() {
    scene.traverse((child) => {
      if (!(child instanceof THREE.Mesh)) return
      child.geometry.dispose()
      child.material.map?.dispose()
      child.material.dispose()
      if (child instanceof THREE.InstancedMesh) child.dispose()
    })
    envMap.dispose()
  }
  return { scene, hubs, setViewWidth, moveBall, dispose }
}
