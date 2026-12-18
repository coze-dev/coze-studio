![Image](https://p9-arcosite.byteimg.com/tos-cn-i-goo7wpa0wc/943f576df3424fa98580c2ad18946719~tplv-goo7wpa0wc-image.image)

<div align="center"><p>
<a href="#what-is-newcoze">Newcoze</a> •
<a href="#feature-list">Feature list</a> •
<a href="#quickstart">Quickstart</a> •
<a href="#developer-guide">Developer Guide</a>
</p>
<p>
  <img alt="License" src="https://img.shields.io/badge/license-apache2.0-blue.svg">
  <img alt="Go Version" src="https://img.shields.io/badge/go-%3E%3D%201.27-blue">
</p>

English | [中文](README.zh_CN.md)

</div>

## What is Newcoze?

[Newcoze](https://www.newcoze.com/home) is an all-in-one AI agent development tool. Providing the latest large models and tools, various development modes and frameworks, Newcoze offers the most convenient AI agent development environment, from development to deployment. 

* **Provides all core technologies needed for AI agent development**: prompt, RAG, plugin, workflow, enabling developers to focus on creating the core value of AI.
* **Ready to use for professional AI agent development at the lowest cost**: Newcoze provides developers with complete app templates and build frameworks, allowing you to quickly construct various AI agents and turn creative ideas into reality.

Newcoze, derived from the "Newcoze Development Platform" which has served tens of thousands of enterprises and millions of developers, we have made its core engine completely open. It is a one-stop visual development tool for AI Agents that makes creating, debugging, and deploying AI Agents unprecedentedly simple. Through Newcoze's visual design and build tools, developers can quickly create and debug agents, apps, and workflows using no-code or low-code approaches, enabling powerful AI app development and more customized business logic. It's an ideal choice for building low-code AI products tailored . Newcoze aims to lower the threshold for AI agent development and application, encouraging community co-construction and sharing for deeper exploration and practice in the AI field.

The backend of Newcoze is developed using Golang, the frontend uses React + TypeScript, and the overall architecture is based on microservices and built following domain-driven design (DDD) principles. Provide developers with a high-performance, highly scalable, and easy-to-customize underlying framework to help them address complex business needs.
## Feature list
| **Module** | **Feature** |
| --- | --- |
| Model service | Manage the model list, integrate services such as OpenAI and Volcengine |
| Build agent | * Build, publish, and manage agent <br> * Support configuring workflows, knowledge bases, and other resources |
| Build apps | * Create and publish apps <br> * Build business logic through workflows |
| Build a workflow | Create, modify, publish, and delete workflows |
| Develop resources | Support creating and managing the following resources: <br> * Plugins <br> * Knowledge bases <br> * Databases <br> * Prompts |
| API and SDK | * Create conversations, initiate chats, and other OpenAPI <br> * Integrate agents or apps into your own app through Chat SDK |

## Quickstart
Learn how to obtain and deploy the open-source version of Newcoze, quickly build projects, and experience Newcoze's open-source version.

Environment requirements:

* Before installing Newcoze, please ensure that your machine meets the following minimum system requirements: 2 Core、4 GB
* Pre-install Docker and Docker Compose, and start the Docker service.

Deployment steps:

1. Retrieve the source code.
   ```Bash
   # Clone code
   git clone https://github.com/newcoze/newcoze.git
   ```
2. Deploy and start the single-instance quick-start service. The backend image (`newcoze-server:local`) and frontend image (`newcoze-web:local`) are built locally from this repository; PostgreSQL, Redis and Gotenberg are started alongside them. The first build compiles the frontend and backend from source, so it may take a while.

   ```Bash
   cd newcoze
   # for macOS or Linux
   make web
   # for Windows (or to run the commands manually)
   cp ./docker/.env.postgres.example ./docker/.env
   docker compose -f ./docker/docker-compose-postgres.yml up -d --build
   ```

   For common startup failure issues, **please refer to the [FAQ](https://github.com/newcoze/newcoze/wiki/9.-FAQ)**.
3.	Register an account by visiting `http://localhost:8888/sign`, entering your username and password, and clicking the Register button.
4.	Configure the model at `http://localhost:8888/admin/#model-management` by adding a new model. (The image version must be greater than or equal to 0.5.0.)
5.	Visit Newcoze at `http://localhost:8888/`.

> [!WARNING]
> If you want to deploy Newcoze in a public network environment, it is recommended to assess security risks before you begin, and take corresponding protection measures. Possible security risks include account registration functions, Python execution environments in workflow code nodes, Newcoze Server listening address configurations, SSRF (Server - Side Request Forgery), and some horizontal privilege escalations in APIs.  For more details, refer to [Quickstart](https://github.com/newcoze/newcoze/wiki/2.-Quickstart#security-risks-in-public-networks).

## Developer Guide

* **Project Configuration**:
   * [Model Configuration](https://github.com/newcoze/newcoze/wiki/3.-Model-configuration): Before deploying the open-source version of Newcoze, you must configure the model service. Otherwise, you cannot select models when building agents, workflows, and apps.
   * [Plugin Configuration](https://github.com/newcoze/newcoze/wiki/4.-Plugin-Configuration): To use official plugins from the plugin store, you must first configure the plugins and add the authentication keys for third-party services.
   * [Basic Component Configuration](https://github.com/newcoze/newcoze/wiki/5.-Basic-component-configuration): Learn how to configure components such as image uploaders to use functions like image uploading in Newcoze .
* [API Reference](https://github.com/newcoze/newcoze/wiki/6.-API-Reference): The Newcoze Community Edition API and Chat SDK are authenticated using Personal Access Token, providing APIs for conversations and workflows.
* [Development Guidelines](https://github.com/newcoze/newcoze/wiki/7.-Development-Standards):
   * [Project Architecture](https://github.com/newcoze/newcoze/wiki/7.-Development-Standards#project-architecture): Learn about the technical architecture and core components of the open-source version of Newcoze.
   * [Code Development and Testing](https://github.com/newcoze/newcoze/wiki/7.-Development-Standards#code-development-and-testing): Learn how to perform secondary development and testing based on the open-source version of Newcoze.
   * [Troubleshooting](https://github.com/newcoze/newcoze/wiki/7.-Development-Standards#troubleshooting): Learn how to view container states and system logs.

## Using the open-source version of Newcoze
> Regarding how to use Newcoze, refer to the [Newcoze Development Platform Official Documentation Center](https://www.newcoze.com/open/docs) for more information. Please note that certain features, such as tone customization, are limited to the commercial version. Differences between the open-source and commercial versions can be found in the **Feature List**.


* [Quick Start](https://www.newcoze.com/open/docs/guides/quickstart): Quickly build an AI assistant agent with Newcoze.
* [Developing Agents](https://www.newcoze.com/open/docs/guides/agent_overview): Learn how to create, build, publish, and manage agents. You can use functions such as knowledge, plugins, etc., to resolve model hallucination and lack of expertise in professional fields. In addition, Newcoze provides rich memory features that enable agents to generate more accurate responses based on a personal user's historical conversations during interactions.
* [Develop workflows](https://www.newcoze.com/open/docs/guides/workflow): A workflow is a set of executable instructions used to implement business logic or complete specific tasks. It structures data flow and task processing for apps or agents. Newcoze provides a visual canvas where you can quickly build workflows by dragging and dropping nodes.
* [Resources such as plugins](https://www.newcoze.com/open/docs/guides/plugin): In Newcoze, workflows, plugins, databases, knowledge bases, and variables are collectively referred to as resources.
* **API & SDK**: Newcoze supports [API related to chat and workflows](https://github.com/newcoze/newcoze/wiki/6.-API-Reference), and you can also integrate agents or apps with local business systems through [Chat SDK](https://www.newcoze.com/open/docs/developer_guides/web_sdk_overview).
* [Tutorials for practice](https://www.newcoze.com/open/docs/tutorial/chat_sdk_web_online_customer_service): Learn how to use Newcoze to implement various AI scenarios, such as building web-based online customer service using Chat SDK.

## License
This project uses the Apache 2.0 license. For details, please refer to the [LICENSE](https://github.com/newcoze/newcoze/blob/main/LICENSE-APACHE) file.
## Open Source Notice
Newcoze is a modified fork of [Coze Studio](https://github.com/coze-dev/coze-studio), which is licensed under the Apache License 2.0. All source files keep the original copyright notice (`Copyright 2025 coze-dev Authors`). See [NOTICE](https://github.com/newcoze/newcoze/blob/main/NOTICE) for the full list of modifications — rebranding to Newcoze / 纽扣 with a newly drawn button logo and brand colour, and the PostgreSQL-only data plane.

"Coze" and related names or logos are trademarks of their respective owners. This fork is not affiliated with or endorsed by the original project or its maintainers.
## Community contributions
We welcome community contributions. For contribution guidelines, please refer to [CONTRIBUTING](https://github.com/newcoze/newcoze/blob/main/CONTRIBUTING.md) and [Code of conduct](https://github.com/newcoze/newcoze/blob/main/CODE_OF_CONDUCT.md). We look forward to your contributions!
## Security and privacy
If you discover potential security issues in the project, or believe you may have found a security issue, please notify the ByteDance security team through our [security center](https://security.bytedance.com/src) or [vulnerability reporting email](mailto:sec@bytedance.com).
Please **do not** create public GitHub Issues.
## Join Community

We are committed to building an open and friendly developer community. All developers interested in AI Agent development are welcome to join us!

### 🐛 Issue Reports & Feature Requests
To efficiently track and resolve issues while ensuring transparency and collaboration, we recommend participating through:
- **GitHub Issues**: [Submit bug reports or feature requests](https://github.com/newcoze/newcoze/issues)
- **Pull Requests**: [Contribute code or documentation improvements](https://github.com/newcoze/newcoze/pulls)

### 💬 Technical Discussion & Communication
Join our technical discussion groups to share experiences with other developers and stay updated with the latest project developments:

**Feishu Group Chat**  
Scan the QR code below with Feishu mobile app to join:

![Image](https://p9-arcosite.byteimg.com/tos-cn-i-goo7wpa0wc/0a49081e8f3743e8bf3dcdded4bb571a~tplv-goo7wpa0wc-image.image)

**Discord Server**  
Click to join: [Newcoze Community](https://discord.gg/sTVN9EVS4B)

**Telegram Group**  
Click to join: Telegram Group [Newcoze](https://t.me/+pP9CkPnomDA0Mjgx)

## Acknowledgments
Thank you to all the developers and community members who have contributed to the Newcoze project. Special thanks:

* The [Eino](https://github.com/cloudwego/eino) framework team - providing powerful support for Newcoze's agent and workflow runtime engines, model abstractions and implementations, and knowledge base indexing and retrieval
* The [FlowGram](https://github.com/bytedance/flowgram.ai) team - providing a high-quality workflow building engine for Newcoze's frontend workflow canvas editor
* The [Hertz](https://github.com/cloudwego/hertz) team - Go HTTP framework with high-performance and strong-extensibility for building micro-services
* All users who participated in testing and feedback
